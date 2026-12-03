// praisekit — PraiseROAD 엔진이 맥 기능을 쓰려고 부르는 작은 도우미
// made by. Nevertheless_D
//
//   praisekit ocr <그림>…   맥 글자 인식(Vision)으로 줄마다 글자와 위치(0~1, 왼쪽 위 기준)를 JSON 한 줄씩 내보내요
//   praisekit ai-status     맥 안의 AI(Apple Intelligence)를 쓸 수 있는지 알려 줘요
//   praisekit ai            표준 입력 {"instructions","prompt"} → 맥 안의 AI 의 답 {"ok","text"}
//   praisekit selftest <출력.png>   시험용 악보 그림을 그려요 (맥 빌드 서버 시험)
//
//   인터넷을 쓰지 않아요. 엔진의 자식으로만 돌고 일을 마치면 바로 끝나요.

import AppKit
import CoreGraphics
import Foundation
import ImageIO
import Vision
#if canImport(FoundationModels)
import FoundationModels
#endif

func emit(_ obj: [String: Any]) {
    if let d = try? JSONSerialization.data(withJSONObject: obj, options: [.withoutEscapingSlashes]), let s = String(data: d, encoding: .utf8) {
        FileHandle.standardOutput.write((s + "\n").data(using: .utf8)!)
    }
}

// MARK: - 글자 인식

func loadImage(_ path: String) -> CGImage? {
    let url = URL(fileURLWithPath: path) as CFURL
    guard let src = CGImageSourceCreateWithURL(url, nil) else { return nil }
    // 아주 큰 스캔(4960 × 7017)은 긴 쪽 3200 으로 줄여서 읽어요 (글자 인식 정확도는 그대로, 훨씬 빨라요)
    let opts: [CFString: Any] = [
        kCGImageSourceCreateThumbnailFromImageAlways: true,
        kCGImageSourceCreateThumbnailWithTransform: true,
        kCGImageSourceThumbnailMaxPixelSize: 3200,
    ]
    return CGImageSourceCreateThumbnailAtIndex(src, 0, opts as CFDictionary)
}

func ocr(_ path: String) {
    guard let img = loadImage(path) else {
        emit(["file": path, "error": "그림을 열지 못했어요", "lines": []])
        return
    }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    req.usesLanguageCorrection = false // 코드(G/B, F#m7)를 낱말로 고치지 않게
    req.minimumTextHeight = 0.006
    if #available(macOS 13.0, *) {
        req.revision = VNRecognizeTextRequestRevision3
        req.automaticallyDetectsLanguage = false
    }
    req.recognitionLanguages = ["ko-KR", "en-US"]
    let handler = VNImageRequestHandler(cgImage: img, options: [:])
    do {
        try handler.perform([req])
    } catch {
        emit(["file": path, "error": "글자 인식 실패: \(error.localizedDescription)", "lines": []])
        return
    }
    var lines: [[String: Any]] = []
    for o in req.results ?? [] {
        guard let c = o.topCandidates(1).first else { continue }
        let b = o.boundingBox // 왼쪽 아래 기준 → 왼쪽 위 기준으로
        lines.append([
            "t": c.string, "c": Double(c.confidence),
            "x": Double(b.minX), "y": Double(1 - b.maxY), "w": Double(b.width), "h": Double(b.height),
        ])
    }
    emit(["file": path, "w": img.width, "h": img.height, "lines": lines])
}

// MARK: - 맥 안의 AI

func aiStatus() {
    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        let model = SystemLanguageModel.default
        switch model.availability {
        case .available:
            emit(["available": true, "reason": "Apple Intelligence · 켜져 있음"])
        case .unavailable(let why):
            var reason = "이 맥에서는 쓸 수 없어요"
            switch why {
            case .appleIntelligenceNotEnabled: reason = "Apple Intelligence가 꺼져 있어요 (시스템 설정에서 켤 수 있어요)"
            case .deviceNotEligible: reason = "이 맥은 Apple Intelligence를 지원하지 않아요"
            case .modelNotReady: reason = "Apple Intelligence가 준비 중이에요 (잠시 뒤 다시 확인해요)"
            @unknown default: break
            }
            emit(["available": false, "reason": reason])
        }
        return
    }
    emit(["available": false, "reason": "macOS 26 이상에서 쓸 수 있어요"])
    #else
    emit(["available": false, "reason": "이 버전에는 맥 안의 AI 기능이 없어요"])
    #endif
}

func ai() {
    let input = FileHandle.standardInput.readDataToEndOfFile()
    guard let obj = try? JSONSerialization.jsonObject(with: input) as? [String: Any],
          let prompt = obj["prompt"] as? String else {
        emit(["ok": false, "error": "요청을 읽지 못했어요"])
        return
    }
    let instructions = (obj["instructions"] as? String) ?? ""
    #if canImport(FoundationModels)
    if #available(macOS 26.0, *) {
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any] = ["ok": false, "error": "답이 없어요"]
        Task.detached {
            do {
                let session = LanguageModelSession(instructions: instructions)
                let r = try await session.respond(to: prompt, options: GenerationOptions(temperature: 0.3))
                out = ["ok": true, "text": r.content]
            } catch {
                out = ["ok": false, "error": "\(error)"]
            }
            sem.signal()
        }
        sem.wait()
        emit(out)
        return
    }
    #endif
    emit(["ok": false, "error": "맥 안의 AI 를 쓸 수 없어요"])
}

// MARK: - 시험용 악보 그림 (맥 빌드 서버에서 글자 인식을 확인해요)

func selftest(_ out: String) {
    let w = 1400, h = 1000
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: w, pixelsHigh: h, bitsPerSample: 8, samplesPerPixel: 4,
                               hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    NSColor.white.setFill()
    NSRect(x: 0, y: 0, width: w, height: h).fill()
    func draw(_ s: String, _ x: CGFloat, _ yTop: CGFloat, _ size: CGFloat, bold: Bool = false) {
        let font = NSFont(name: bold ? "AppleSDGothicNeo-Bold" : "AppleSDGothicNeo-Regular", size: size) ?? NSFont.systemFont(ofSize: size)
        let a: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: NSColor.black]
        NSAttributedString(string: s, attributes: a).draw(at: NSPoint(x: x, y: CGFloat(h) - yTop - size))
    }
    draw("감사의 노래", 540, 40, 56, bold: true)
    draw("홍길동", 1180, 130, 26)
    for (i, y) in [230.0, 520.0].enumerated() {
        draw(i == 0 ? "G      D/F#      Em7      C" : "Am7      D7      G", 120, CGFloat(y), 30)
        NSColor.black.setStroke()
        for j in 0..<5 {
            let p = NSBezierPath()
            p.move(to: NSPoint(x: 100, y: CGFloat(h) - CGFloat(y) - 60 - CGFloat(j) * 12))
            p.line(to: NSPoint(x: 1300, y: CGFloat(h) - CGFloat(y) - 60 - CGFloat(j) * 12))
            p.stroke()
        }
        draw(i == 0 ? "주 님 께 감 사 드 려 요" : "은 혜 로 살 아 가 네", 140, CGFloat(y) + 140, 34)
    }
    NSGraphicsContext.restoreGraphicsState()
    try? rep.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: out))
    print(out)
}

// MARK: - 시작

let args = CommandLine.arguments
guard args.count >= 2 else {
    FileHandle.standardError.write("usage: praisekit ocr <files…> | ai-status | ai | selftest <out.png>\n".data(using: .utf8)!)
    exit(2)
}
switch args[1] {
case "ocr":
    for p in args.dropFirst(2) { autoreleasepool { ocr(p) } }
case "ai-status":
    aiStatus()
case "ai":
    ai()
case "selftest":
    selftest(args.count > 2 ? args[2] : "/tmp/praisekit-selftest.png")
default:
    exit(2)
}
