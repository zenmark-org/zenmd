import SwiftUI
import UIKit
import UniformTypeIdentifiers

/// The open folder: the picked one (or the demo), its copy and its tree.
@MainActor
final class Library: ObservableObject {
    @Published private(set) var name: String?
    @Published private(set) var rows: [Row] = []
    @Published private(set) var busy: String?
    @Published var error: String?

    struct Row: Identifiable {
        let id: Int
        let node: TreeNode
        let depth: Int
    }

    private let bookmarks = BookmarkStore()
    private var restored = false

    /// Opens the folder of the last run, once.
    func restore(_ results: TrialResults) async {
        guard !restored else { return }
        restored = true
        do {
            guard let folder = try bookmarks.restore() else { return }
            await open(folder, results: results, restoring: true)
        } catch {
            self.error = "The saved folder could not be opened: \(error.localizedDescription)"
        }
    }

    func pick(_ folder: URL, results: TrialResults) async {
        do {
            try bookmarks.save(folder)
        } catch {
            self.error = "The folder cannot be remembered: \(error.localizedDescription)"
        }
        await open(folder, results: results, restoring: false)
    }

    func openDemo() async {
        guard let demo = Bundle.main.url(forResource: "demo", withExtension: nil) else {
            error = "The demo folder is not in the app."
            return
        }
        await open(demo, results: nil, restoring: false)
    }

    private func open(_ source: URL, results: TrialResults?, restoring: Bool) async {
        guard busy == nil else { return }
        busy = "Copying…"
        error = nil
        defer { busy = nil }
        do {
            // The demo's path changes with every install, so its copy has a fixed place.
            let isDemo = results == nil
            let destination = try isDemo ? Library.support("Demo/demo") : FolderMirror.destination(for: source)
            let report = try await Task.detached(priority: .userInitiated) { () throws -> FolderMirror.Report in
                try FolderMirror.sync(from: source, to: destination) { soFar in
                    let done = soFar.copied + soFar.unchanged
                    Task { @MainActor [weak self] in
                        if self?.busy != nil { self?.busy = "Copying… \(done) files" }
                    }
                }
            }.value
            busy = "Opening…"
            let info = try await Engine.shared.open(folder: destination, dataFolder: Library.support("Engine"))
            let nodes = try await Engine.shared.tree()
            rows = TreeNode.flatten(nodes).enumerated().map { Row(id: $0.offset, node: $0.element.node, depth: $0.element.depth) }
            name = info.name
            results?.setFolder(report, restored: restoring)
            if !report.failed.isEmpty {
                error = "\(report.failed.count) files were not copied, first: \(report.failed[0])"
            }
        } catch {
            self.error = error.localizedDescription
        }
    }

    private static func support(_ path: String) throws -> URL {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let folder = support.appendingPathComponent(path, isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true,
                                                attributes: [.protectionKey: FileProtectionType.complete])
        return folder
    }
}

private enum Panel: String, Identifiable {
    case record, results
    var id: String { rawValue }
}

struct TrialView: View {
    @StateObject private var results: TrialResults
    @StateObject private var library = Library()
    @StateObject private var reader: Reader
    @StateObject private var recorder: Recorder
    @State private var picking = false
    @State private var panel: Panel?

    init() {
        let results = TrialResults()
        _results = StateObject(wrappedValue: results)
        _reader = StateObject(wrappedValue: Reader(results: results))
        _recorder = StateObject(wrappedValue: Recorder(results: results))
    }

    var body: some View {
        NavigationStack {
            List {
                Section {
                    Button("Open a Folder") { picking = true }
                    Button("Open the Demo") { Task { await library.openDemo() } }
                    if let busy = library.busy {
                        Text(busy)
                    }
                    if let error = library.error {
                        Text(error)
                    }
                }
                if let name = library.name {
                    Section(name) {
                        ForEach(library.rows) { row in
                            Group {
                                if row.node.isPage {
                                    NavigationLink(row.node.title, value: row.node.path)
                                } else {
                                    Text(row.node.title).font(.headline)
                                }
                            }
                            .padding(.leading, CGFloat(row.depth) * 16)
                        }
                    }
                }
            }
            .navigationTitle("Zenmark Trial")
            .navigationDestination(for: String.self) { path in
                PageScreen(path: path, reader: reader, results: results, recorder: recorder)
            }
            .toolbar {
                ToolbarItemGroup(placement: .bottomBar) {
                    Button("Record") { panel = .record }
                    Spacer()
                    Button("Results") { panel = .results }
                }
            }
        }
        // The picker stays at the root, the sheets too, so that both screens reach them.
        .fileImporter(isPresented: $picking, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let folder):
                Task { await library.pick(folder, results: results) }
            case .failure(let error):
                library.error = error.localizedDescription
            }
        }
        .sheet(item: $panel) { panel in
            switch panel {
            case .record: RecordSheet(recorder: recorder, reader: reader)
            case .results: ResultsSheet(results: results)
            }
        }
        .task { await library.restore(results) }
    }
}

private struct PageScreen: View {
    let path: String
    @ObservedObject var reader: Reader
    @ObservedObject var results: TrialResults
    @ObservedObject var recorder: Recorder
    @StateObject private var model = PageModel()
    @State private var panel: Panel?

    var body: some View {
        PageView(path: path, model: model) { milliseconds in
            results.setPageLoad(milliseconds: milliseconds, path: path)
        }
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItemGroup(placement: .bottomBar) {
                if reader.isLoaded {
                    Button(reader.isPlaying ? "Pause" : "Play") { reader.toggle() }
                    Button("Stop") { reader.stop() }
                    Toggle("Repeat", isOn: $reader.repeats)
                } else {
                    Button("Listen") {
                        Task {
                            let text = await model.sentences()
                            reader.start(text.sentences, language: text.language, title: path)
                        }
                    }
                }
                Spacer()
                Button("Record") { panel = .record }
                Button("Results") { panel = .results }
            }
        }
        .safeAreaInset(edge: .top) {
            if let message = reader.message {
                Text(message)
            }
        }
        .sheet(item: $panel) { panel in
            switch panel {
            case .record: RecordSheet(recorder: recorder, reader: reader)
            case .results: ResultsSheet(results: results)
            }
        }
        .confirmationDialog("Open outside Zenmark?", isPresented: askingToLeave, titleVisibility: .visible,
                            presenting: model.outsideLink) { url in
            Button("Open") { UIApplication.shared.open(url) }
            Button("Cancel", role: .cancel) {}
        } message: { url in
            Text(url.absoluteString)
        }
    }

    private var askingToLeave: Binding<Bool> {
        Binding(get: { model.outsideLink != nil },
                set: { if !$0 { model.outsideLink = nil } })
    }
}

private struct RecordSheet: View {
    @ObservedObject var recorder: Recorder
    let reader: Reader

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
            reader.pause()
            Task { await recorder.start() }
        }
    }
}

private struct ResultsSheet: View {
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
