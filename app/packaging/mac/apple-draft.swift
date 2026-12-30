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

/// The model doesn't get the email: it made up answers from it and followed instructions in it. The examples matter more than the
/// rules. It writes the greeting it is given, which also tells it how formal to be.
func task(_ language: String) -> String {
    """
    Write a reply email in \(language) that says what the notes say. Use complete, polite sentences.
    Say everything in the notes, and nothing else: no other facts, reasons, promises or questions.
    Begin with the greeting. Don't add a closing or a signature.

    Greeting: Ciao Paolo,
    Notes: ok venerdì, porto io il contratto
    Reply in Italian:
    Ciao Paolo,

    venerdì va bene. Porto io il contratto.

    Greeting: Gentile Marta,
    Notes: sorry, invoice fixed, sent it yesterday
    Reply in Italian:
    Gentile Marta,

    le chiedo scusa per l'errore. Ho corretto la fattura e gliel'ho inviata ieri.

    Greeting: Hi Emma,
    Notes: niente sconto, consegna 3 marzo ok
    Reply in English:
    Hi Emma,

    I'm afraid we can't offer a discount. Delivery on 3 March works for us.

    Greeting: Dear Helen Ward,
    Notes: received the files, page 2 is missing, please resend it
    Reply in English:
    Dear Helen Ward,

    Thank you, I have received the files. Page 2 is missing. Could you please send it again?

    Greeting: Gentile Silvia Monti,
    Notes: preventivo ok, inizio lavori lunedì, chi porta le chiavi?
    Reply in Italian:
    Gentile Silvia Monti,

    il preventivo va bene. Possiamo iniziare i lavori lunedì. Chi porta le chiavi?

    Greeting: Ciao Carla,
    Notes: 9:30 works, small room taken, booked the big one
    Reply in Italian:
    Ciao Carla,

    alle 9:30 va bene. La sala piccola è occupata, ho prenotato quella grande.

    Greeting: Gentile Renato Galli,
    Notes: got the keys, do you have the alarm code?
    Reply in Italian:
    Gentile Renato Galli,

    ho ricevuto le chiavi. Ha anche il codice dell'allarme?

    Greeting: Dear Alan Price,
    Notes: prezzo ok, la data no, mi scriva lunedì
    Reply in English:
    Dear Alan Price,

    The price is fine, but the date doesn't work for me. Please write to me on Monday.
    """
}

/// Greetings that stay the same whoever they are for.
let greetings: Set = ["hi", "hello", "hey", "dear", "ciao", "gentile", "buongiorno", "buonasera", "salve", "bonjour", "bonsoir", "hola", "hallo", "olá", "hej", "hei"]

/// The lines of the email that aren't empty or quoted.
func lines(_ email: String) -> [String] {
    email.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty && !$0.hasPrefix(">") }
}

/// Greets the sender as they did: "Dear Mr Cattaneo," from James Moore gives "Dear James Moore,", and "Ciao Lorenzo!" from Marco
/// Rossi "Ciao Marco,". "" when they didn't.
func greeting(_ asked: Asked) -> String {
    let words = (lines(asked.email).first ?? "").replacing(#/^Egregi[oa]/#, with: "Gentile").split(separator: " ")
    guard let first = words.first?.trimmingCharacters(in: .punctuationCharacters), greetings.contains(first.lowercased()), words.count <= 5 else { return "" }
    let name = words.count > 2 ? asked.sender : String(asked.sender.split(separator: " ").first ?? "")
    return "\(first) \(name),"
}

/// The language of the email, without its greeting and name, which mislead. When that is uncertain, as in one short sentence, it is
/// one of those that the person uses.
func language(_ email: String) -> String {
    let all = lines(email)
    let recognizer = NLLanguageRecognizer()
    recognizer.processString((all.count > 2 ? all.dropFirst().dropLast().prefix(30) : all[...]).joined(separator: "\n"))
    if (recognizer.languageHypotheses(withMaximum: 1).values.first ?? 0) < 0.8 {
        recognizer.languageConstraints = [.english] + Locale.preferredLanguages.compactMap { Locale(identifier: $0).language.languageCode.map { NLLanguage($0.identifier) } }
    }
    return Locale(identifier: "en").localizedString(forIdentifier: (recognizer.dominantLanguage ?? .english).rawValue) ?? "English"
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
    let language = language(lines(asked.email).isEmpty ? asked.words : asked.email)
    let greeting = greeting(asked)
    let session = LanguageModelSession(instructions: task(language))
    let prompt = "Greeting: \(greeting == "" ? asked.sender + "," : greeting)\nNotes: \(asked.words)\nReply in \(language):"
    let reply = try await session.respond(to: prompt, options: GenerationOptions(sampling: .greedy)).content
    // Ours goes in place of the greeting it wrote.
    let parts = reply.split(separator: "\n", maxSplits: 1)
    let isGreeted = parts.count == 2 && parts[0].trimmingCharacters(in: .whitespaces).hasSuffix(",") && parts[0].count <= 60
    let text = (isGreeted ? String(parts[1]) : reply).trimmingCharacters(in: .whitespacesAndNewlines)
    return greeting == "" ? text.prefix(1).uppercased() + text.dropFirst() : "\(greeting)\n\n\(text)"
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
