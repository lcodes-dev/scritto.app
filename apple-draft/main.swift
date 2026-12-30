// scritto-apple-draft: Apple's on-device model for Draft reply, beside the app in Scritto.app. core/ai_apps/ai_drafting.blood runs it.
//
//   scritto-apple-draft --check   prints nothing when the model is ready, or what is wrong. Fails on a Mac that can't have it.
//   scritto-apple-draft           reads the task, an empty line and the conversation, and prints the reply.
//
// It is a program of its own because Blood can't call Swift, and so that Scritto still opens on a macOS without the model.
import Foundation

#if canImport(FoundationModels)
import FoundationModels
#endif

/// As `conversation_as_text` puts them between the emails, oldest first, with what was made from them last.
let betweenEmails = "\n\n----------\n\n"
let madeFromThem = "Made from this conversation:"

func stop(_ problem: String) -> Never {
    FileHandle.standardError.write(Data((problem + "\n").utf8))
    exit(1)
}

#if canImport(FoundationModels)
@available(macOS 26, *)
func check() {
    switch SystemLanguageModel.default.availability {
    case .available: break
    case .unavailable(.appleIntelligenceNotEnabled): print("Turned off in System Settings")
    case .unavailable(.modelNotReady): print("Still being downloaded by macOS")
    case .unavailable: stop("This Mac can't have Apple Intelligence.")
    }
}

enum Reason { case tooLong, language, refused, other }

/// macOS 27 has another type for the same errors, which Swift knows since 6.4.
@available(macOS 26, *)
func reason(_ error: any Error) -> Reason {
    #if compiler(>=6.4)
    if #available(macOS 27, *), let error = error as? LanguageModelError {
        switch error {
        case .contextSizeExceeded: return .tooLong
        case .unsupportedLanguageOrLocale: return .language
        case .guardrailViolation, .refusal: return .refused
        default: return .other
        }
    }
    #endif
    switch error as? LanguageModelSession.GenerationError {
    case .exceededContextWindowSize: return .tooLong
    case .unsupportedLanguageOrLocale: return .language
    case .guardrailViolation, .refusal: return .refused
    default: return .other
    }
}

/// Leaves out half of the older emails or, when there is one, the end of it, where the quoted emails are. False when nothing is left to cut.
func shorten(_ parts: inout [String]) -> Bool {
    let last = parts.count - (parts.last!.hasPrefix(madeFromThem) ? 2 : 1)
    if last > 0 {
        parts.removeFirst((last + 1) / 2)
    } else if last == 0, parts[0].count > 500 {
        parts[0] = String(parts[0].prefix(parts[0].count * 2 / 3))
    } else {
        return false
    }
    return true
}

@available(macOS 26, *)
func draft(_ asked: String) async {
    guard let gap = asked.range(of: "\n\n") else { stop("There was nothing to answer.") }
    var parts = asked[gap.upperBound...].components(separatedBy: betweenEmails)
    while true {
        do {
            // The task is apart from the emails: the model follows instructions above what a prompt says.
            let session = LanguageModelSession(instructions: String(asked[..<gap.lowerBound]))
            print(try await session.respond(to: parts.joined(separator: betweenEmails)).content)
            return
        } catch {
            switch reason(error) {
            case .tooLong: if !shorten(&parts) { stop("the conversation is too long for it.") }
            case .language: stop("it doesn't know the language of this conversation.")
            case .refused: stop("its safety rules don't let it answer this conversation.")
            case .other: stop(error.localizedDescription)
            }
        }
    }
}

if #available(macOS 26, *) {
    if CommandLine.arguments.contains("--check") {
        check()
    } else {
        await draft(String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self))
    }
    exit(0)
}
#endif
stop("Apple Intelligence needs macOS 26.")
