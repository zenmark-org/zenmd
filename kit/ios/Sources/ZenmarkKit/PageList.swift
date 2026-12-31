import SwiftUI

/// The folder's pages, or the matches while searching; the folder's menu heads it.
struct PageList: View {
    @ObservedObject var library: Library
    @ObservedObject var model: PageListModel
    let features: Features
    /// The list is a screen of its own: what the page would say is said here.
    let alone: Bool
    @Binding var searching: Bool
    let chooseFolder: () -> Void
    let choose: (String) -> Void
    @State private var query = ""
    @State private var found: SearchResult?
    @State private var searchError: String?

    var body: some View {
        ScrollViewReader { proxy in
            List {
                if library.folder == nil {
                    placeholders
                } else if features.find && !query.isEmpty {
                    matches
                } else if features.nav {
                    pages
                } else if let home = library.folder?.home, !home.isEmpty {
                    Button("Home") { choose(home) }
                }
            }
            .listStyle(.sidebar)
            .environment(\.defaultMinListRowHeight, PageList.rowHeight)
            .onChange(of: library.page, initial: true) { _, _ in reveal(proxy) }
            .onChange(of: library.folder?.session) { _, _ in reveal(proxy) }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) { foot }
        .navigationTitle(library.name)
        .navigationBarTitleDisplayMode(.inline)
        .toolbarTitleMenu { folderMenu }
        .modifier(SearchField(shown: features.find, query: $query, searching: $searching))
        .task(id: "\(library.folder?.session ?? 0)/\(query)") { await search() }
    }

    /// Marks the page read, also after a link led to it.
    private func reveal(_ proxy: ScrollViewProxy) {
        guard let path = library.page else { return }
        model.reveal(path, in: library.nodes)
        if let row = model.row(of: path, in: library.nodes) {
            Task { @MainActor in proxy.scrollTo(row) }
        }
    }

    @ViewBuilder private var folderMenu: some View {
        Button("Open Another Folder…", systemImage: "folder", action: chooseFolder)
        let others = library.others
        if !others.isEmpty {
            Section("Recent") {
                ForEach(others) { entry in
                    Button(entry.name) { Task { await library.openRecent(entry) } }
                }
                Menu("Remove from Recent") {
                    ForEach(others) { entry in
                        Button(entry.name, role: .destructive) { library.remove(entry) }
                    }
                }
            }
        }
        Button("Close Folder", systemImage: "xmark", action: library.close)
    }

    private var placeholders: some View {
        ForEach(0..<8, id: \.self) { _ in
            Text("A page of the folder")
                .redacted(reason: .placeholder)
                .accessibilityHidden(true)
        }
    }

    private var pages: some View {
        ForEach(model.visible(library.nodes)) { item in
            let marked = item.node.isPage && item.node.path == library.page
            HStack(spacing: 4) {
                if item.hasChildren {
                    Button {
                        model.toggle(item)
                    } label: {
                        Image(systemName: model.folded.contains(item.id) ? "chevron.right" : "chevron.down")
                            .font(.caption)
                            .frame(width: PageList.indent, height: PageList.rowHeight)
                            .contentShape(Rectangle())
                    }
                    .accessibilityLabel((model.folded.contains(item.id) ? "Unfold " : "Fold ") + item.node.title)
                } else {
                    Spacer().frame(width: PageList.indent)
                }
                Button {
                    if item.node.isPage {
                        choose(item.node.path)
                    } else {
                        model.toggle(item)
                    }
                } label: {
                    Text(item.node.title)
                        .font(item.node.isPage ? .body : .headline)
                        .multilineTextAlignment(.leading)
                        .frame(maxWidth: .infinity, minHeight: PageList.rowHeight, alignment: .leading)
                        .contentShape(Rectangle())
                }
                .accessibilityAddTraits(marked ? .isSelected : [])
            }
            // Two buttons in one row: each takes its own taps.
            .buttonStyle(.borderless)
            .foregroundStyle(.primary)
            .padding(.leading, CGFloat(item.depth) * 16)
            .listRowInsets(EdgeInsets(top: 0, leading: 4, bottom: 0, trailing: 8))
            .listRowBackground(marked ? RoundedRectangle(cornerRadius: 8).fill(Color.primary.opacity(0.1)) : nil)
        }
    }

    /// Rows as close as the Mac's sidebar, still easy to tap.
    static let rowHeight: CGFloat = 36
    static let indent: CGFloat = 28

    @ViewBuilder private var foot: some View {
        Group {
            if library.picturesLeft > 0 {
                Text("Getting pictures… \(library.picturesLeft)")
            } else if case .updating(let files) = library.state {
                Text(files > 0 ? "Updating… \(files) files" : "Updating…")
            } else if library.state == .opening {
                Text(library.stage.text)
            } else if let message = library.unreachableMessage {
                if alone {
                    OutOfReach(library: library, message: message, choose: chooseFolder)
                }
            } else if let error = library.error {
                Text(error)
            }
        }
        .font(.footnote)
        .foregroundStyle(.secondary)
        .padding(.horizontal)
        .padding(.vertical, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private var matches: some View {
        if let message = searchError {
            Text(message)
        } else if let found = found {
            if found.pages.isEmpty {
                Text("No matches.")
            }
            ForEach(found.pages, id: \.path) { page in
                Button {
                    choose(page.path)
                } label: {
                    VStack(alignment: .leading) {
                        Text(page.title)
                        if let match = page.matches.first {
                            Text(match.text)
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                                .lineLimit(2)
                        }
                    }
                }
            }
            if found.truncated {
                Text("More matches are not shown.")
            }
        }
    }

    private func search() async {
        searchError = nil
        guard features.find, !query.isEmpty, let folder = library.folder else {
            found = nil
            return
        }
        do {
            // Typing on cancels this wait, and with it the search.
            try await Task.sleep(nanoseconds: 200_000_000)
            let result = try await folder.search(query)
            if !Task.isCancelled {
                found = result
            }
        } catch is CancellationError {
        } catch {
            if !Task.isCancelled {
                searchError = error.localizedDescription
            }
        }
    }
}

private struct SearchField: ViewModifier {
    let shown: Bool
    @Binding var query: String
    @Binding var searching: Bool

    func body(content: Content) -> some View {
        if shown {
            content.searchable(text: $query, isPresented: $searching, prompt: "Search")
        } else {
            content
        }
    }
}
