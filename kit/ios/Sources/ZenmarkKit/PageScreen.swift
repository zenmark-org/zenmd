import SwiftUI
import UIKit

struct PageScreen: View {
    let folder: Folder
    let path: String
    /// Passes on the player's changes (AppServices).
    @ObservedObject var services: AppServices
    @Binding var panel: Panel?
    @StateObject private var model = PageModel()

    init(folder: Folder, path: String, services: AppServices, panel: Binding<Panel?>) {
        self.folder = folder
        self.path = path
        self.services = services
        _panel = panel
    }

    var body: some View {
        PageView(folder: folder, path: path, model: model) { milliseconds in
            services.results.setPageLoad(milliseconds: milliseconds, path: path)
        }
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItemGroup(placement: .bottomBar) {
                if let reader = services.reader {
                    if reader.isLoaded {
                        Button(reader.isPlaying ? "Pause" : "Play") { reader.toggle() }
                        Button("Stop") { reader.stop() }
                        Toggle("Repeat", isOn: Binding(get: { reader.repeats },
                                                       set: { reader.repeats = $0 }))
                    } else {
                        Button("Listen") {
                            Task {
                                let text = await model.sentences()
                                reader.start(text.sentences, language: text.language, title: path)
                            }
                        }
                    }
                }
                Spacer()
                if services.recorder != nil {
                    Button("Record") { panel = .record }
                }
                Button("Results") { panel = .results }
            }
        }
        .safeAreaInset(edge: .top) {
            if let message = services.reader?.message {
                Text(message)
            }
        }
        .confirmationDialog("Open outside the app?", isPresented: askingToLeave, titleVisibility: .visible,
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
