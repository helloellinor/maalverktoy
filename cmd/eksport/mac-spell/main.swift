// A spelling service for macOS: the system asks, this answers.
// Prototype for sak 313. Every way of checking is one small function
// of the same shape, kept in the list `checks`.

import AppKit

/// One thing a check found wrong with a word.
struct Finding {
    let reason: String
    let better: [String]
}

/// A check looks at one word and says nothing or a finding.
typealias Check = (String) -> Finding?

let home = FileManager.default.homeDirectoryForCurrentUser

/// Every written form in the word bank, lower case.
let wordBank: Set<String> = {
    let url = home.appendingPathComponent("Library/Spelling/Ordbanken.dic")
    guard let text = try? String(contentsOf: url, encoding: .utf8) else {
        return []
    }
    var set = Set<String>()
    for line in text.split(separator: "\n").dropFirst() {
        set.insert(line.lowercased())
    }
    return set
}()

/// Mistakes made before, with what was right (mitt/rettingar.jsonl).
let ownCorrections: [String: String] = {
    let url = home.appendingPathComponent("målvevet/mitt/rettingar.jsonl")
    guard let text = try? String(contentsOf: url, encoding: .utf8) else {
        return [:]
    }
    var map: [String: String] = [:]
    for line in text.split(separator: "\n") {
        guard let data = line.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data),
              let row = obj as? [String: Any],
              let wrong = row["feil"] as? String,
              let right = row["rett"] as? String,
              !wrong.contains(" ") else { continue }
        map[wrong.lowercased()] = right
    }
    return map
}()

/// Check 1: a mistake you have made before.
func madeBefore(_ word: String) -> Finding? {
    guard let right = ownCorrections[word.lowercased()] else { return nil }
    return Finding(reason: "retta før", better: [right])
}

/// Bokmål words that are also letters-for-letters valid somewhere in
/// Nynorsk («en» is a preposition in «en gros»), so no word list
/// catches them. In running Nynorsk they are slips.
let bokmalSlips: [String: String] = [
    "en": "ein", "et": "eit", "hun": "ho", "hennes": "hennar",
    "noe": "noko", "noen": "nokon", "mye": "mykje", "bare": "berre",
    "fra": "frå", "hva": "kva", "hvem": "kven", "hvor": "kvar",
    "hvordan": "korleis", "hvorfor": "kvifor", "uke": "veke",
    "nå": "no", "selv": "sjølv", "ikke": "ikkje", "jeg": "eg",
]

/// Check 2: a Bokmål word where Nynorsk has another.
func bokmalSlip(_ word: String) -> Finding? {
    guard let right = bokmalSlips[word.lowercased()] else { return nil }
    return Finding(reason: "bokmål", better: [right])
}

/// Check 3: the form is not in the word bank.
func notInWordBank(_ word: String) -> Finding? {
    let w = word.lowercased()
    if wordBank.isEmpty || wordBank.contains(w) { return nil }
    if w.allSatisfy({ $0.isNumber || $0.isPunctuation }) { return nil }
    guard let apple = appleGuesses(word) else { return nil }
    var better = apple
    for s in near(w) where !better.contains(s) { better.append(s) }
    return Finding(reason: "korkje Apple eller ordbanken kjenner det",
                   better: Array(better.prefix(8)))
}

/// Apple's own Nynorsk checker, asked as a second opinion: nil when
/// Apple accepts the word, else Apple's suggestions. A word gets a
/// red line only when both Apple and the word bank reject it.
func appleGuesses(_ word: String) -> [String]? {
    let apple = NSSpellChecker.shared
    let r = apple.checkSpelling(of: word, startingAt: 0, language: "nn",
                                wrap: false, inSpellDocumentWithTag: 0,
                                wordCount: nil)
    if r.location == NSNotFound { return nil }
    let whole = NSRange(location: 0, length: (word as NSString).length)
    return apple.guesses(forWordRange: whole, in: word, language: "nn",
                         inSpellDocumentWithTag: 0) ?? []
}

/// Fixed expressions in the word bank («til stades»), by each word.
let phrasesByWord: [String: [String]] = {
    let url = home.appendingPathComponent(
        "Library/Spelling/Ordbanken.phrases")
    guard let text = try? String(contentsOf: url, encoding: .utf8) else {
        return [:]
    }
    var map: [String: [String]] = [:]
    for line in text.split(separator: "\n") {
        for w in line.split(separator: " ") {
            map[String(w), default: []].append(String(line))
        }
    }
    return map
}()

/// Whether word stands inside a fixed expression at this place, so
/// that «stades» is right after «til» though it is no word alone.
func inFixedPhrase(_ word: String, at range: Range<String.Index>,
                   in text: String) -> Bool {
    guard let phrases = phrasesByWord[word.lowercased()] else {
        return false
    }
    let from = text.index(range.lowerBound, offsetBy: -40,
                          limitedBy: text.startIndex) ?? text.startIndex
    let to = text.index(range.upperBound, offsetBy: 40,
                        limitedBy: text.endIndex) ?? text.endIndex
    let around = text[from..<to].lowercased()
    return phrases.contains { around.contains($0) }
}

/// The checks, in the order they are asked. Add new ones here.
let checks: [Check] = [madeBefore, bokmalSlip, notInWordBank]

/// Words in the bank one edit away from w.
func near(_ w: String) -> [String] {
    let letters = Array("abcdefghijklmnoprstuvyæøå")
    let c = Array(w)
    var out: [String] = []
    var seen = Set<String>()
    func add(_ cand: [Character]) {
        let s = String(cand)
        if s != w, wordBank.contains(s), seen.insert(s).inserted {
            out.append(s)
        }
    }
    for i in 0...c.count {
        if i < c.count {
            var d = c; d.remove(at: i); add(d)
            for l in letters { var r = c; r[i] = l; add(r) }
        }
        if i + 1 < c.count { var t = c; t.swapAt(i, i + 1); add(t) }
        for l in letters { var n = c; n.insert(l, at: i); add(n) }
    }
    return Array(out.prefix(8))
}

/// The first finding any check has for word.
func finding(for word: String) -> Finding? {
    for check in checks {
        if let f = check(word) { return f }
    }
    return nil
}

final class Speller: NSObject, NSSpellServerDelegate {
    func spellServer(_ sender: NSSpellServer,
                     findMisspelledWordIn text: String,
                     language: String,
                     wordCount: UnsafeMutablePointer<Int>,
                     countOnly: Bool) -> NSRange {
        var count = 0
        var hit = NSRange(location: NSNotFound, length: 0)
        let whole = text.startIndex..<text.endIndex
        text.enumerateSubstrings(in: whole, options: .byWords) {
            word, range, _, stop in
            count += 1
            guard !countOnly, let word, finding(for: word) != nil else {
                return
            }
            if inFixedPhrase(word, at: range, in: text) { return }
            if sender.isWord(inUserDictionaries: word,
                             caseSensitive: false) { return }
            record("flag", word, context: sentence(at: range, in: text))
            hit = NSRange(range, in: text)
            stop = true
        }
        wordCount.pointee = count
        return hit
    }

    func spellServer(_ sender: NSSpellServer,
                     suggestGuessesForWord word: String,
                     inLanguage language: String) -> [String]? {
        let f = finding(for: word)
        record("ask", word, offered: f?.better ?? [])
        return f?.better
    }

    /// Hook: you chose Learn Spelling. The checker was wrong.
    func spellServer(_ sender: NSSpellServer, didLearnWord word: String,
                     inLanguage language: String) {
        record("learn", word)
    }

    /// Hook: you chose Unlearn Spelling. The word is wrong after all.
    func spellServer(_ sender: NSSpellServer, didForgetWord word: String,
                     inLanguage language: String) {
        record("forget", word)
    }
}

/// Where the hooks write: one JSON object per line.
let feedbackLog = home.appendingPathComponent(
    "målvevet/mitt/spell-feedback.jsonl")

/// Flags already written in this run, so a word is logged once.
var flagged = Set<String>()

/// record appends one event to the feedback log. Events: "flag" (a
/// red line was drawn), "ask" (suggestions were shown), "learn" and
/// "forget" (your verdict on the checker).
func record(_ event: String, _ word: String, context: String = "",
            offered: [String] = []) {
    if event == "flag", !flagged.insert(word.lowercased()).inserted {
        return
    }
    var row: [String: Any] = [
        "time": ISO8601DateFormatter().string(from: Date()),
        "event": event, "word": word,
    ]
    if !context.isEmpty { row["context"] = context }
    if !offered.isEmpty { row["offered"] = offered }
    guard var data = try? JSONSerialization.data(
        withJSONObject: row, options: [.sortedKeys]) else { return }
    data.append(0x0A)
    if let h = try? FileHandle(forWritingTo: feedbackLog) {
        h.seekToEndOfFile()
        h.write(data)
        try? h.close()
    } else {
        try? data.write(to: feedbackLog)
    }
}

/// The sentence around a word, so a flag can be judged later.
func sentence(at range: Range<String.Index>, in text: String) -> String {
    let stops: Set<Character> = [".", "!", "?", "\n"]
    var from = range.lowerBound
    while from > text.startIndex,
          !stops.contains(text[text.index(before: from)]) {
        from = text.index(before: from)
    }
    var to = range.upperBound
    while to < text.endIndex, !stops.contains(text[to]) {
        to = text.index(after: to)
    }
    return text[from..<to].trimmingCharacters(in: .whitespaces)
}

// `-check word…` answers on the command line, for testing.
if CommandLine.arguments.dropFirst().first == "-text" {
    // `-text "a sentence"` runs the whole service path on it.
    var text = CommandLine.arguments.dropFirst(2).joined(separator: " ")
    var n = 0
    var bad: [String] = []
    while true {
        let r = Speller().spellServer(NSSpellServer(),
            findMisspelledWordIn: text, language: "nn",
            wordCount: &n, countOnly: false)
        guard r.location != NSNotFound,
              let range = Range(r, in: text) else { break }
        bad.append(String(text[range]))
        text = String(text[range.upperBound...])
    }
    print(bad.isEmpty ? "✓" : "✗ " + bad.joined(separator: ", "))
    exit(0)
}
if CommandLine.arguments.dropFirst().first == "-check" {
    for w in CommandLine.arguments.dropFirst(2) {
        if let f = finding(for: w) {
            print(w, "✗", f.reason, f.better.joined(separator: ", "))
        } else {
            print(w, "✓")
        }
    }
    exit(0)
}

let server = NSSpellServer()
let speller = Speller()
server.delegate = speller
// ASCII only: the system builds the service's port name from it.
let vendor = "Maalvevet"
var registered = false
// Only a language of its own: Apple keeps "nn", and is asked above.
for language in ["nn-hognorsk"] {
    if server.registerLanguage(language, byVendor: vendor) {
        registered = true
    }
}
if !registered {
    FileHandle.standardError.write(Data("no language registered\n".utf8))
    exit(1)
}
server.run()
