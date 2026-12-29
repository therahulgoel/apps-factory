import Foundation
import Vision

// Confirm the fixture is on screen, not just that the simulator returned a PNG.
let url = URL(fileURLWithPath: CommandLine.arguments[1])
let request = VNRecognizeTextRequest()
request.recognitionLevel = .accurate
request.recognitionLanguages = ["en-US"]
try VNImageRequestHandler(url: url, options: [:]).perform([request])
let text = (request.results ?? []).compactMap { $0.topCandidates(1).first?.string }
    .joined(separator: " ").lowercased()
guard text.contains("orbit is running") else {
    FileHandle.standardError.write(Data("Orbit was not visible in the screenshot. Inspect the CI artifact.\n".utf8))
    exit(1)
}
print("Orbit launch screen verified")
