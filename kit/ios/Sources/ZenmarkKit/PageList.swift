import SwiftUI

/// The folder buttons, then the pages, or the matches while searching.
struct PageList: View {
    @ObservedObject var library: Library
    let features: Features
    @Binding var picking: Bool
    @State private var query = ""
    @State private var found: SearchResult?
    @State private var searchError: String?

    init(library: Library, features: Features, picking: Binding<Bool>) {
        self.library = library
        self.features = features
        _picking = picking
    }

    var body: some View {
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
            if let folder = library.folder {
                if features.find && !query.isEmpty {
                    matches
                } else {
                    Section(folder.name) {
                        if features.nav {
                            pages
                        } else if !folder.home.isEmpty {
                            Button("Home") { library.page = folder.home }
                        }
                    }
                }
            }
        }
        .modifier(SearchField(shown: features.find, query: $query))
        .task(id: "\(library.folder?.session ?? 0)/\(query)") { await search() }
    }

    private var pages: some View {
        ForEach(library.rows) { row in
            Group {
                if row.node.isPage {
                    Button(row.node.title) { library.page = row.node.path }
                } else {
                    Text(row.node.title).font(.headline)
                }
            }
            .padding(.leading, CGFloat(row.depth) * 16)
        }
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
                    library.page = page.path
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

    func body(content: Content) -> some View {
        if shown {
            content.searchable(text: $query, prompt: "Search")
        } else {
            content
        }
    }
}
