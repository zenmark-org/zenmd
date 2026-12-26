import SwiftUI
import UniformTypeIdentifiers

enum Panel: String, Identifiable {
    case record, results
    var id: String { rawValue }
}

/// A window: the page list and the page, as a stack when the width is compact and
/// side by side when it is regular.
struct RootView: View {
    let brand: Brand
    @ObservedObject private var services: AppServices
    @StateObject private var library: Library
    @Environment(\.horizontalSizeClass) private var widthClass
    @State private var picking = false
    @State private var panel: Panel?

    init(brand: Brand, services: AppServices) {
        self.brand = brand
        self.services = services
        _library = StateObject(wrappedValue: Library(services: services))
    }

    var body: some View {
        ZStack {
            if widthClass == .regular {
                NavigationSplitView {
                    list
                } detail: {
                    NavigationStack {
                        if let path = library.page {
                            page(path)
                        } else {
                            Text("No page is open.")
                        }
                    }
                }
            } else {
                NavigationStack {
                    list
                        .navigationDestination(item: $library.page) { path in
                            page(path)
                        }
                }
            }
        }
        // The picker and the sheet stay at the root, so that every layout reaches them.
        .fileImporter(isPresented: $picking, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let folder):
                Task { await library.pick(folder) }
            case .failure(let error):
                library.error = error.localizedDescription
            }
        }
        .sheet(item: $panel) { panel in
            switch panel {
            case .record:
                if let recorder = services.recorder {
                    RecordSheet(recorder: recorder, reader: services.reader)
                }
            case .results:
                ResultsSheet(results: services.results)
            }
        }
        .task { await library.restore() }
    }

    private var list: some View {
        PageList(library: library, features: services.features, picking: $picking)
            .navigationTitle(brand.name)
            .toolbar {
                ToolbarItemGroup(placement: .bottomBar) {
                    if services.recorder != nil {
                        Button("Record") { panel = .record }
                    }
                    Spacer()
                    Button("Results") { panel = .results }
                }
            }
    }

    @ViewBuilder private func page(_ path: String) -> some View {
        if let folder = library.folder {
            PageScreen(folder: folder, path: path, services: services, panel: $panel)
                // A web view serves one session and one first page: another of either is another view.
                .id("\(folder.session)/\(path)")
        }
    }
}
