import SwiftUI
import UIKit

/// The button that shows or hides the page list, or in a stack goes back to it.
struct ListButton {
    var stacked = false
    let shown: Bool
    let toggle: () -> Void
}

/// The page, with back and forward above it.
struct ReaderView: View {
    @ObservedObject var library: Library
    @ObservedObject var pages: PageController
    /// Passes on the player's changes (AppServices).
    @ObservedObject var services: AppServices
    @Binding var panel: Panel?
    let listButton: ListButton?
    let chooseFolder: () -> Void

    var body: some View {
        Group {
            if library.page == nil && library.folder != nil {
                Text("No page is open.")
                    .foregroundStyle(.secondary)
            } else {
                PageView(controller: pages)
                    .ignoresSafeArea(edges: .bottom)
            }
        }
        .navigationTitle(library.title)
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItemGroup(placement: .topBarLeading) {
                if let list = listButton {
                    // In a stack, not a chevron: that is the history's, beside it.
                    Button(list.shown ? "Hide page list" : "Show page list",
                           systemImage: list.stacked ? "list.bullet" : "sidebar.leading", action: list.toggle)
                }
                Button("Back", systemImage: "chevron.backward") { library.back() }
                    .accessibilityLabel(label("Back", library.history.previous))
                    .keyboardShortcut("[")
                    .disabled(!library.history.canGoBack)
                Button("Forward", systemImage: "chevron.forward") { library.forward() }
                    .accessibilityLabel(label("Forward", library.history.next))
                    .keyboardShortcut("]")
                    .disabled(!library.history.canGoForward)
            }
            if services.reader != nil || services.recorder != nil || services.features.trial {
                ToolbarItemGroup(placement: .bottomBar) {
                    listen
                    Spacer()
                    if services.recorder != nil {
                        Button("Record") { panel = .record }
                    }
                    if services.features.trial {
                        Button("Results") { panel = .results }
                    }
                }
            }
        }
        .safeAreaInset(edge: .top, spacing: 0) { messages }
        .confirmationDialog("Open outside the app?", isPresented: askingToLeave, titleVisibility: .visible,
                            presenting: pages.outsideLink) { url in
            Button("Open") { UIApplication.shared.open(url) }
            Button("Cancel", role: .cancel) {}
        } message: { url in
            Text(url.absoluteString)
        }
        .task(id: library.notice) {
            guard library.notice != nil else { return }
            try? await Task.sleep(nanoseconds: 3_000_000_000)
            if !Task.isCancelled {
                library.notice = nil
            }
        }
    }

    private func label(_ direction: String, _ place: Place?) -> String {
        place.map { "\(direction) to \(library.title(of: $0.path))" } ?? direction
    }

    @ViewBuilder private var listen: some View {
        if let reader = services.reader {
            if reader.isLoaded {
                Button(reader.isPlaying ? "Pause" : "Play") { reader.toggle() }
                Button("Stop") { reader.stop() }
                Toggle("Repeat", isOn: Binding(get: { reader.repeats },
                                               set: { reader.repeats = $0 }))
            } else {
                Button("Listen") {
                    let title = library.title
                    Task {
                        let text = await pages.sentences()
                        reader.start(text.sentences, language: text.language, title: title)
                    }
                }
            }
        }
    }

    private var messages: some View {
        VStack(spacing: 8) {
            if let message = library.unreachableMessage {
                OutOfReach(library: library, message: message, choose: chooseFolder)
                    .frame(maxWidth: .infinity)
                    .background(.bar)
            }
            if library.pageChanged {
                Button("Updated · Show") { library.showChanged() }
                    .buttonStyle(.bordered)
                    .controlSize(.large)
                    .buttonBorderShape(.capsule)
                    .background(.background, in: Capsule())
                    .accessibilityLabel("The page was updated. Show the new one")
            }
            if let notice = library.notice {
                Text(notice)
                    .font(.footnote)
                    .padding(8)
                    .background(.bar, in: Capsule())
            }
            if let message = services.reader?.message {
                Text(message)
            }
        }
    }

    private var askingToLeave: Binding<Bool> {
        Binding(get: { pages.outsideLink != nil },
                set: { if !$0 { pages.outsideLink = nil } })
    }
}

/// The folder can't be read, and its copy is on screen.
struct OutOfReach: View {
    let library: Library
    let message: String
    let choose: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            Text(message)
                .multilineTextAlignment(.center)
                .padding(.top, 8)
            HStack(spacing: 24) {
                Button("Try Again") { Task { await library.tryAgain() } }
                    .frame(minHeight: 44)
                Button("Choose Again", action: choose)
                    .frame(minHeight: 44)
            }
            .buttonStyle(.borderless)
        }
        .font(.footnote)
        .padding(.horizontal)
    }
}
