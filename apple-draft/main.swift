// scritto-apple-draft: Apple's on-device model, beside the app in Scritto.app. core/ai_apps/ai_drafting.blood runs it.
//
//   scritto-apple-draft --check   prints nothing when the model is ready, or what is wrong. Fails on a Mac that can't have it.
//   scritto-apple-draft           reads {"words", "sender", "email"} and prints the reply that says those words.
//
// It is a program of its own because Blood can't call Swift, and so that Scritto still opens on a macOS without the model.
import Foundation
import NaturalLanguage

#if canImport(FoundationModels)
import FoundationModels
#endif

struct Asked: Decodable {
    let words: String
    let sender: String
    let email: String
}

func stop(_ problem: String) -> Never {
    FileHandle.standardError.write(Data((problem + "\n").utf8))
    exit(1)
}

/// The model doesn't get the email: it made up answers from it and followed instructions in it. Of the email it knows the
/// language and how it begins, which tells how formal the reply should be.
func task(_ language: String) -> String {
    """
    Write a reply email in \(language) that says what the notes say. Use complete, polite sentences.
    Say everything in the notes, and nothing else: no other facts, reasons, promises or questions.
    Greet the person as formally as they greeted the writer. Don't add a closing or a signature.

    To: Paolo Verdi
    Their greeting: Ciao Luca,
    Notes: ok venerdì, porto io il contratto
    Reply in Italian:
    Ciao Paolo,

    venerdì va bene. Porto io il contratto.

    To: Marta Neri
    Their greeting: Gentile Luca,
    Notes: sorry, invoice fixed, sent it yesterday
    Reply in Italian:
    Gentile Marta,

    le chiedo scusa per l'errore. Ho corretto la fattura e gliel'ho inviata ieri.

    To: Emma Clark
    Their greeting: Hi Luca,
    Notes: niente sconto, consegna 3 marzo ok
    Reply in English:
    Hi Emma,

    I'm afraid we can't offer a discount. Delivery on 3 March works for us.
    """
}

/// The first line, when it is no more than a greeting.
func greeting(_ email: String) -> String {
    let first = email.split(separator: "\n").first.map { $0.trimmingCharacters(in: .whitespaces) } ?? ""
    return first.count <= 40 && first.split(separator: " ").count <= 5 ? first : ""
}

func language(_ text: String) -> String {
    let code = NLLanguageRecognizer.dominantLanguage(for: text)?.rawValue ?? "en"
    return Locale(identifier: "en").localizedString(forIdentifier: code) ?? "English"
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

@available(macOS 26, *)
func write(_ asked: Asked) async throws -> String {
    let language = language(asked.email)
    let session = LanguageModelSession(instructions: task(language))
    let prompt = "To: \(asked.sender)\nTheir greeting: \(greeting(asked.email))\nNotes: \(asked.words)\nReply in \(language):"
    return try await session.respond(to: prompt, options: GenerationOptions(sampling: .greedy)).content
}

if #available(macOS 26, *) {
    if CommandLine.arguments.contains("--check") {
        check()
        exit(0)
    }
    do {
        print(try await write(JSONDecoder().decode(Asked.self, from: FileHandle.standardInput.readDataToEndOfFile())))
        exit(0)
    } catch {
        stop(error.localizedDescription)
    }
}
#endif
stop("Apple Intelligence needs macOS 26.")
