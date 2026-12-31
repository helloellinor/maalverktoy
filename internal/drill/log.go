package drill

// The log is the truth. Every answer, every card added or dropped, is
// one line in dir/log.jsonl, from this server or from any other device
// the reader has; what is due, the stars and the streak are replayed
// from it (state.go). Two devices with the same lines agree, whatever
// order the lines came in. The format is in SPEC.md.

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// The types of events.
const (
	Answer     = "answer"
	CardAdd    = "card.add"
	CardRemove = "card.remove"
	Place      = "place"
	MarkSet    = "mark.set"
	MarkDelete = "mark.delete"
	NoteSet    = "note.set"
	EditionSet = "edition.set" // this edition of the work is chosen
	ReadSet    = "read.set"
	ReadClear  = "read.clear"

	// A bookmark is named by its book, block and offset.
	BookmarkSet    = "bookmark.set"
	BookmarkDelete = "bookmark.delete"
)

// The kinds of cards.
const (
	Word = "word" // which word is missing
	Line = "line" // who says this

	// Old Norse aloud
	Sound = "sound" // which sound has this letter
	Rhyme = "rhyme" // which word shares the stave rhyme
	Aloud = "aloud" // say it, then judge yourself

	// Passage hides the words of a mark: say them, then judge yourself.
	Passage = "passage"
)

var kinds = []string{Word, Line, Sound, Rhyme, Aloud, Passage}

// The kinds of marks: what the reader says the words are. These are in
// the log for good; the names on the page are in cmd/tenar/markkinds.go.
const (
	Quote      = "quote"      // to be quoted
	Typo       = "typo"       // spelled wrong
	Vocabulary = "vocabulary" // a word to have and use
	Unclear    = "unclear"    // not understood
	Unsorted   = "none"       // from before there were kinds
)

// lineKinds is the kind each line stands for, by the n of the mark.
var lineKinds = map[int]string{1: Quote, 2: Typo, 3: Vocabulary, 4: Unclear}

// Event is one line of the log. Dev and Seq name it: each device counts
// its own events from 1, with no gaps.
type Event struct {
	Dev  string    `json:"dev"`
	Seq  int       `json:"seq"`
	T    time.Time `json:"t"` // with the reader's own UTC offset
	Type string    `json:"type"`
	Card string    `json:"card,omitempty"`

	// card.add: what the card asks, so that the log stands alone
	Kind   string `json:"kind,omitempty"`
	Book   string `json:"book,omitempty"` // place and read too
	Part   string `json:"part,omitempty"` // place too
	Block  string `json:"block,omitempty"`
	Form   string `json:"form,omitempty"`
	Text   string `json:"text,omitempty"`
	Answer string `json:"answer,omitempty"`

	// answer
	Choices []string `json:"choices,omitempty"`
	Chose   string   `json:"chose,omitempty"`
	Right   bool     `json:"right,omitempty"`
	Ms      int      `json:"ms,omitempty"`

	// place: how far into the part, 0–1, and the number the book
	// itself counts by there (page, §, stanza); on a sound card,
	// where the letters begin in the text
	Frac float64 `json:"frac,omitempty"`
	N    int     `json:"n,omitempty"` // on a mark, which of the four

	// mark.set: the words Text, from the offset From in Block to the
	// offset To in Last, or in Block when Last is empty. bookmark.set:
	// the first words, Text, of a line that begins at From in Block
	Mark string `json:"mark,omitempty"`
	From int    `json:"from,omitempty"`
	Last string `json:"last,omitempty"`
	To   int    `json:"to,omitempty"`

	// mark.set: Kind says what the words are (Quote and the others), and
	// Done takes the mark off its list. One that is left out changes
	// nothing.
	Done *bool `json:"done,omitempty"`

	raw json.RawMessage // the line as it came
}

// Log is the log of one reader.
type Log struct {
	mu     sync.Mutex
	dir    string
	dev    string
	reader string
	events []Event // ordered by before
	have   map[string]int
	state  *State
	broken error // the file could not be read: nothing is written
	// half is where a half written last line starts, or -1
	half int64
}

// LogFile is the name of the log in the reader's folder.
const LogFile = "log.jsonl"

// OpenLog reads the log in dir. A log that cannot be read is opened
// empty and stays closed to writing, so nothing is lost.
func OpenLog(dir string) *Log {
	l := &Log{dir: dir, have: map[string]int{},
		state: NewState(), half: -1}
	data, err := os.ReadFile(filepath.Join(dir, LogFile))
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			l.broken = err
		}
		return l
	}
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(nil, 1<<20)
	for n := 1; s.Scan(); n++ {
		if len(bytes.TrimSpace(s.Bytes())) == 0 {
			continue
		}
		e, err := ParseEvent(slices.Clone(s.Bytes()))
		if err != nil {
			// The last line may be half written, after a crash.
			if !bytes.HasSuffix(data, []byte("\n")) &&
				bytes.HasSuffix(data, s.Bytes()) {
				l.half = int64(len(data) - len(s.Bytes()))
				continue
			}
			l.broken = fmt.Errorf("%s, line %d: %w", LogFile, n,
				err)
			return l
		}
		l.events = append(l.events, e)
		l.have[e.Dev] = max(l.have[e.Dev], e.Seq)
	}
	l.broken = s.Err()
	l.replay()
	return l
}

// Broken tells why the log is closed, or nil.
func (l *Log) Broken() error { return l.broken }

// Close shuts the log to writing.
func (l *Log) Close(why error) { l.broken = why }

func before(a, b Event) int {
	if c := a.T.Compare(b.T); c != 0 {
		return c
	}
	if c := strings.Compare(a.Dev, b.Dev); c != 0 {
		return c
	}
	return a.Seq - b.Seq
}

func (l *Log) replay() {
	slices.SortFunc(l.events, before)
	l.state = NewState()
	for _, e := range l.events {
		l.state.Apply(e)
	}
}

// put takes in events that are on disk already.
func (l *Log) put(events []Event) {
	late := len(l.events) == 0 ||
		before(l.events[len(l.events)-1], events[0]) < 0
	late = late && slices.IsSortedFunc(events, before)
	l.events = append(l.events, events...)
	for _, e := range events {
		l.have[e.Dev] = e.Seq
		if late {
			l.state.Apply(e)
		}
	}
	if !late {
		l.replay()
	}
}

// write adds the lines to the file, all or none as far as a file can.
func (l *Log) write(events []Event) error {
	if l.broken != nil {
		return l.broken
	}
	var b bytes.Buffer
	for _, e := range events {
		b.Write(e.raw)
		b.WriteByte('\n')
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(l.dir, LogFile),
		os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if l.half >= 0 {
		if err := f.Truncate(l.half); err != nil {
			return err
		}
		l.half = -1
	}
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	last := []byte{'\n'}
	if end > 0 {
		if _, err := f.ReadAt(last, end-1); err != nil {
			return err
		}
	}
	line := b.Bytes()
	if last[0] != '\n' { // whole, but for the line break
		line = append([]byte{'\n'}, line...)
	}
	if _, err := f.Write(line); err != nil {
		f.Truncate(end)
		return err
	}
	return nil
}

// Add writes events of this server's own, numbered from here.
func (l *Log) Add(events ...Event) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.broken != nil {
		return l.broken
	}
	if len(events) == 0 {
		return nil
	}
	dev, err := l.device()
	if err != nil {
		return err
	}
	for i := range events {
		e := &events[i]
		e.Dev, e.Seq = dev, l.have[dev]+1+i
		if e.raw, err = json.Marshal(e); err != nil {
			return err
		}
		if len(e.raw) > maxLine {
			return ErrTooLong
		}
	}
	if err := l.write(events); err != nil {
		return err
	}
	l.put(events)
	return nil
}

// ErrGap means that events are missing before the ones sent.
var ErrGap = errors.New("events are missing before these")

// Merge takes in events from another device. Those that are here
// already are passed over, so sending twice does no harm; check may
// refuse the ones that are new.
func (l *Log) Merge(events []Event, check func(Event) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.device(); err != nil {
		return err
	}
	next := map[string]int{}
	var fresh []Event
	for _, e := range events {
		n, ok := next[e.Dev]
		if !ok {
			n = l.have[e.Dev] + 1
		}
		switch {
		case e.Seq < n:
			continue
		case e.Seq > n || e.Dev == l.dev:
			return ErrGap
		}
		if err := check(e); err != nil {
			return err
		}
		next[e.Dev] = n + 1
		fresh = append(fresh, e)
	}
	if len(fresh) == 0 {
		return nil
	}
	if err := l.write(fresh); err != nil {
		return err
	}
	l.put(fresh)
	return nil
}

// Since gives the lines the caller lacks, when it has every device's
// events up to the number in have.
func (l *Log) Since(have map[string]int) []json.RawMessage {
	l.mu.Lock()
	defer l.mu.Unlock()
	var missing []Event
	for _, e := range l.events {
		if e.Seq > have[e.Dev] {
			missing = append(missing, e)
		}
	}
	// each device's own order, so a caller cut off halfway has no gap
	slices.SortStableFunc(missing, func(a, b Event) int {
		if c := strings.Compare(a.Dev, b.Dev); c != 0 {
			return c
		}
		return a.Seq - b.Seq
	})
	ut := []json.RawMessage{}
	for _, e := range missing {
		ut = append(ut, e.raw)
	}
	return ut
}

// Have is the last event known from each device.
func (l *Log) Have() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	ut := map[string]int{}
	for d, n := range l.have {
		ut[d] = n
	}
	return ut
}

// Look reads the state while nothing changes it.
func (l *Log) Look(f func(*State)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	f(l.state)
}

// Device is this server's name in the log.
func (l *Log) Device() (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.device()
}

// Reader is who the log belongs to: the first name its server had. It
// stays when the machine changes its name, and Device does not.
func (l *Log) Reader() (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err := l.device()
	return l.reader, err
}

// device reads the name from dir/dev.json, or makes one. The name goes
// with the machine: a folder copied to another machine gets a new one
// there, so two servers never number the same device's events.
func (l *Log) device() (string, error) {
	if l.dev != "" {
		return l.dev, nil
	}
	host, _ := os.Hostname()
	var d struct {
		Dev    string `json:"dev"`
		Host   string `json:"host"`
		Reader string `json:"reader,omitempty"` // if not dev
	}
	path := filepath.Join(l.dir, "dev.json")
	if data, err := os.ReadFile(path); err == nil {
		ok := json.Unmarshal(data, &d) == nil &&
			devRE.MatchString(d.Dev)
		if !ok {
			d.Reader = ""
		} else if d.Reader == "" {
			d.Reader = d.Dev
		}
		if ok && d.Host == host {
			l.dev, l.reader = d.Dev, d.Reader
			return l.dev, nil
		}
	}
	id := make([]byte, 4)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	d.Dev, d.Host = "s-"+hex.EncodeToString(id), host
	if d.Reader == "" {
		d.Reader = d.Dev
	}
	data, err := json.Marshal(d)
	if err == nil {
		err = os.MkdirAll(l.dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o600)
	}
	if err != nil {
		return "", err
	}
	l.dev, l.reader = d.Dev, d.Reader
	return l.dev, nil
}

var devRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)

// maxLine is the longest event there is room for. A longer one is never
// written, for the log could not be opened with it.
const maxLine = 16 << 10

// ErrTooLong means that an event is longer than there is room for.
var ErrTooLong = errors.New("event too long")

// ParseEvent reads one line and checks what every event must have.
func ParseEvent(line []byte) (Event, error) {
	var e Event
	if len(line) > maxLine {
		return e, ErrTooLong
	}
	// An unknown event may use a name we know for something else. So may
	// a mark: they were stored before anyone had said what is in them.
	err := json.Unmarshal(line, &e)
	if t := new(json.UnmarshalTypeError); err != nil &&
		(!errors.As(err, &t) || e.Known() && !e.kept()) {
		return e, err
	}
	var b bytes.Buffer
	if err := json.Compact(&b, line); err != nil {
		return e, err
	}
	e.raw = b.Bytes()
	switch {
	case !devRE.MatchString(e.Dev):
		return e, errors.New("bad dev")
	case e.Seq < 1:
		return e, errors.New("bad seq")
	case e.T.Year() < 2000 || e.T.Year() > 2200:
		return e, errors.New("bad t")
	case e.Type == "":
		return e, errors.New("no type")
	case e.Type == CardAdd && (e.Card == "" || e.Kind == ""):
		return e, errors.New("no card or kind")
	}
	if !e.Known() {
		return e, nil
	}
	return check(e)
}

// Known tells whether this reader has the type of event, and the kind of
// card. What it does not know, a newer reader wrote: it is kept and
// passed on, and never closes the log. check alone names what is known.
func (e Event) Known() bool {
	_, err := check(Event{Type: e.Type, Kind: e.Kind, Card: "-",
		Book: "-", Text: "-", Answer: "-"})
	return err == nil
}

// kept tells whether the event is stored whatever is in it: one about a
// mark or a bookmark. What can't be shown never closes the log.
func (e Event) kept() bool {
	switch e.Type {
	case MarkSet, MarkDelete, NoteSet, BookmarkSet, BookmarkDelete:
		return true
	}
	return false
}

// check looks at what each type of event must have.
func check(e Event) (Event, error) {
	switch e.Type {
	case Answer, CardRemove:
		if e.Card == "" {
			return e, errors.New("no card")
		}
	case CardAdd:
		if e.Card == "" || e.Text == "" || e.Answer == "" ||
			!slices.Contains(kinds, e.Kind) {
			return e, errors.New("half a card")
		}
	case Place:
		if e.Book == "" || !(e.Frac >= 0 && e.Frac <= 1) {
			return e, errors.New("bad place")
		}
	case EditionSet:
		if e.Book == "" {
			return e, errors.New("no book")
		}
	case MarkSet, MarkDelete, NoteSet, BookmarkSet, BookmarkDelete:
	case ReadSet, ReadClear:
		if e.Book == "" {
			return e, errors.New("no book")
		}
	default:
		return e, fmt.Errorf("unknown type %q", e.Type)
	}
	return e, nil
}

// WriteFirst makes the log out of what was kept another way, if there
// is no log yet. It is written whole or not at all.
func WriteFirst(dir string, events []Event) error {
	l := &Log{dir: dir}
	dev, err := l.device()
	if err != nil {
		return err
	}
	slices.SortStableFunc(events, func(a, b Event) int {
		return a.T.Compare(b.T)
	})
	var b bytes.Buffer
	for i, e := range events {
		e.Dev, e.Seq = dev, i+1
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if len(line) > maxLine {
			return fmt.Errorf("%s: %w", e.Card, ErrTooLong)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	path := filepath.Join(dir, LogFile)
	if err := os.WriteFile(path+".tmp", b.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
