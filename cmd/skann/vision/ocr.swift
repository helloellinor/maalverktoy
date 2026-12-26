// ocr: read page images with Apple Vision (Norwegian models).
// usage: ocr --langs
//        ocr [--use nb-NO,nn-NO] <image> [more images…]
// --use names the models, first choice first; nn-NO,nb-NO without it.
// Output, one line of text per row, tab-separated:
//   file  minX  minY  maxY  height  text
// Coordinates are 0…1 with y counted from the top of the page.
import Foundation
import Vision
import AppKit

var models = ["nn-NO", "nb-NO"]

// Vision request set up for accurate Norwegian text.
func makeRequest() -> VNRecognizeTextRequest {
    let r = VNRecognizeTextRequest()
    r.recognitionLevel = .accurate
    r.usesLanguageCorrection = true
    r.recognitionLanguages = models
    r.automaticallyDetectsLanguage = false
    return r
}

func warn(_ s: String) {
    FileHandle.standardError.write((s + "\n").data(using: .utf8)!)
}

func f(_ v: CGFloat) -> String { String(format: "%.4f", Double(v)) }

var args = Array(CommandLine.arguments.dropFirst())
if args.first == "--use", args.count > 1 {
    models = args[1].components(separatedBy: ",")
    args.removeFirst(2)
}
if args.first == "--langs" {
    let langs = try makeRequest().supportedRecognitionLanguages()
    print(langs.joined(separator: " "))
    exit(0)
}

for path in args {
    guard let img = NSImage(contentsOfFile: path),
          let cg = img.cgImage(forProposedRect: nil, context: nil,
                               hints: nil) else {
        warn("cannot read \(path)")
        continue
    }
    let req = makeRequest()
    do {
        try VNImageRequestHandler(cgImage: cg).perform([req])
    } catch {
        warn("\(path): \(error)")
        continue
    }
    let name = (path as NSString).lastPathComponent
    for o in req.results ?? [] {
        guard let s = o.topCandidates(1).first?.string else { continue }
        let b = o.boundingBox  // Vision: y from the bottom
        let top = 1 - b.maxY, bottom = 1 - b.minY
        let clean = s.replacingOccurrences(of: "\t", with: " ")
        print([name, f(b.minX), f(top), f(bottom), f(b.height), clean]
            .joined(separator: "\t"))
    }
}
