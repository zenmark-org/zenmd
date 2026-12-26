import SwiftUI
import UIKit

struct RecordSheet: View {
    @ObservedObject var recorder: Recorder
    /// Paused while recording; nil in an app without Listen.
    let reader: Reader?

    var body: some View {
        Form {
            switch recorder.state {
            case .idle:
                record
            case .recording(let since):
                Text("Recording")
                Text(since, style: .timer)
                Button("Done") { Task { await recorder.stop() } }
            case .transcribing:
                Text("Transcribing… the first time, the speech model may be downloading.")
                ProgressView()
            case .done(let text):
                Section("Transcript") {
                    Text(text)
                        .textSelection(.enabled)
                        .onAppear { recorder.textShown() }
                    Button("Copy") { UIPasteboard.general.string = text }
                }
                record
            case .failed(let message):
                Text(message)
                if recorder.kept != nil {
                    Button("Try Again") { Task { await recorder.transcribe() } }
                }
                record
            case .denied:
                Text("The microphone is not allowed.")
                Button("Open Settings") {
                    if let url = URL(string: UIApplication.openSettingsURLString) {
                        UIApplication.shared.open(url)
                    }
                }
            }
        }
    }

    @ViewBuilder private var record: some View {
        if recorder.kept != nil, recorder.state == .idle {
            Button("Transcribe the Kept Recording") { Task { await recorder.transcribe() } }
        }
        Button("Record") {
            reader?.pause()
            Task { await recorder.start() }
        }
    }
}

struct ResultsSheet: View {
    @ObservedObject var results: TrialResults

    var body: some View {
        let report = results.report()
        return Form {
            Text(report)
                .font(.footnote.monospaced())
                .textSelection(.enabled)
            Button("Copy") { UIPasteboard.general.string = report }
            Button("Reset", role: .destructive) { results.reset() }
        }
    }
}
