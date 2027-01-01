# New programs on heim, switched together: stop both, copy what the readers
# have, swap both, start both. The sheet beside it says what is new.
#   heim-swap.sh try     changes nothing: is all as expected?
#   heim-swap.sh up      the new ones; goes back by itself if one won't
#                        start, or the two don't fit each other
#   heim-swap.sh back    the programs before, both. Never the readers' data:
#                        marks and words from after the swap stay
# Beside it lie new/ and sums.txt, with "present-sum new-sum path" on each
# line, the path from ~. The dictionary's line is first, then the library's.
set -eu
umask 077
S=$(cd "$(dirname "$0")" && pwd)
K=$HOME/rollback/before.$(cut -d' ' -f2 "$S/sums.txt" | tail -1 | cut -c1-8)
STATE=$HOME/.local/share/tenar
DICTIONARY=http://127.0.0.1:8091/
READER=http://127.0.0.1:8064/bibliotek/login
PATIENCE=120 # seconds; the first start of a new library is a long one

is() { [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$2" ]; }
# each COMMAND: for every line, with $old $new $path set
each() {
    while read -r old new path; do "$1" || return 1; done < "$S/sums.txt"
}
present() {
    is "$HOME/$path" "$old" || { echo "not as expected: $path"; return 1; }
}
ready() {
    is "$S/new/${path##*/}" "$new" ||
        { echo "not the right new file: $path"; return 1; }
}
live() { is "$HOME/$path" "$new" || { echo "not new yet: $path"; return 1; }; }
kept() {
    is "$K/${path##*/}" "$old" || { echo "not kept: $path"; return 1; }
}
ours() { # a later swap is not for this sheet to undo
    is "$HOME/$path" "$new" || present
}
keep() { cp -p "$HOME/$path" "$K/"; }
beside() { # on the same disk, so that mv is one step
    cp "$FROM/${path##*/}" "$HOME/$path.next" && chmod 755 "$HOME/$path.next"
}
change() { mv "$HOME/$path.next" "$HOME/$path"; }
quiet() { # vakt runs every five minutes: be done before the next time
    echo "waiting for vakt, four minutes at most"
    while [ $((10#$(date +%M) % 5)) -ge 2 ] ||
        [ $((10#$(date +%M%S) % 500)) -lt 15 ]; do sleep 5; done
}
answers() { curl -s -o /dev/null -m 2 "$1"; }
silent() { # nobody listens; one that is only slow is still there
    local code=0
    answers "$1" || code=$?
    [ "$code" = 7 ]
}
stop() { # $1: the tmux session, $2: its address
    tmux kill-session -t "=$1" || true
    for _ in $(seq 100); do silent "$2" && return 0; sleep 0.1; done
    echo "$1 does not stop"; return 1
}
stop_both() { # the library first: it asks the dictionary
    stop grammatik $READER && stop slaaupp $DICTIONARY
}
state() { # what the readers have, as it was. Nothing here puts it back.
    mkdir "$K/state" || return 1
    local f
    for f in "$STATE"/* "$STATE"/.[!.]*; do
        [ -e "$f" ] || continue
        case ${f##*/} in ahead.json | api.log | covers) continue ;; esac
        cp -a "$f" "$K/state/" || { echo "not copied: $f"; return 1; }
    done
    cmp "$STATE/log.jsonl" "$K/state/log.jsonl" || return 1
    # vakt may have been here while the files were copied
    silent $READER && silent $DICTIONARY ||
        { echo "started again too soon"; return 1; }
}
started() { # $1: the address
    while [ $SECONDS -lt $PATIENCE ]; do
        answers "$1" && return 0
        sleep 0.2
    done
    echo "no answer from $1"; return 1
}
start() { # vakt runs once: a second time it would restart a library that is
    # still reading its books.
    SECONDS=0
    "$HOME/vakt.sh" > /dev/null || true
    started $DICTIONARY && started $READER
}
foreign() { # what the library asks the dictionary about a foreign word
    code=$(curl -s -o /dev/null -m 25 -w '%{http_code}' \
        "${DICTIONARY}ordbok/wiktionary?word=kettle" || true)
    case $code in
    200) echo "foreign words: ok" ;;
    503) echo "foreign words: Wiktionary rests; try «foreign» in a minute" ;;
    *) echo "foreign words: $code, the two don't fit"; return 1 ;;
    esac
}
swap() {
    stop_both && state && each change && start && each live && foreign
}
undo() {
    FROM=$K
    each kept && each ours && each beside || return 1
    quiet
    stop_both && each change && start && each present || return 1
    echo "both back as before. What the readers have done since is kept"
}

case ${1-} in
try)
    each present; each ready
    [ -s "$STATE/log.jsonl" ] || { echo "no log in $STATE"; exit 1; }
    [ ! -e "$K" ] || { echo "$K is there already"; exit 1; }
    echo ok ;;
up)
    bash "$0" try
    mkdir -p "${K%/*}"; mkdir "$K"; each keep; each kept
    FROM=$S/new
    each beside
    quiet
    if swap; then
        echo "up. The readers' data from before: $K/state"; exit
    fi
    echo "going back"
    undo || echo "NOT BACK"
    exit 1 ;;
foreign) foreign ;;
back) undo || { echo "NOT BACK"; exit 1; } ;;
*) sed -n '3,7p' "$0"; exit 1 ;;
esac
