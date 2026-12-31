import SwiftUI
import UniformTypeIdentifiers

enum Panel: String, Identifiable {
    case record, results
    var id: String { rawValue }
}

/// A window: the start screen, or the page list and the page. They are side by side or one
/// over the other when the width is regular, and a stack when it is compact.
struct RootView: View {
    /// How the list and the page are laid out.
    enum Columns: Equatable {
        case stack, beside, over
    }

    static func columns(compact: Bool, width: CGFloat) -> Columns {
        compact ? .stack : width >= 1000 ? .beside : .over
    }

    let brand: Brand
    @ObservedObject private var services: AppServices
    @StateObject private var library: Library
    @StateObject private var list = PageListModel()
    @Environment(\.horizontalSizeClass) private var widthClass
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var phase
    /// Each window remembers its list, and what is folded in it.
    @SceneStorage("listHidden") private var listHidden = false
    @SceneStorage("foldedSections") private var folds = ""
    @State private var visibility = NavigationSplitViewVisibility.detailOnly
    /// In a stack: the page is on top of the list.
    @State private var reading = false
    @State private var searching = false
    @State private var picking = false
    @State private var panel: Panel?
    @State private var away = false

    init(brand: Brand, services: AppServices) {
        self.brand = brand
        self.services = services
        _library = StateObject(wrappedValue: Library(services: services))
    }

    private var atStart: Bool { library.folder == nil && library.state != .opening }

    var body: some View {
        GeometryReader { proxy in
            let columns = RootView.columns(compact: widthClass == .compact, width: proxy.size.width)
            content(columns)
                .background { shortcuts(columns) }
                .onChange(of: columns, initial: true) { _, now in
                    visibility = now == .beside && !listHidden ? .all : .detailOnly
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
        .task {
            WebViewPool.shared.warm()
            list.restore(folds)
            await library.restore()
        }
        .onChange(of: list.saved) { _, saved in folds = saved }
        .onChange(of: library.folder == nil) { _, none in
            reading = !none && library.page != nil
        }
        .onChange(of: phase) { _, now in
            if now == .background {
                away = true
                library.saveScroll()
            } else if now == .active && away {
                away = false
                Task { await library.refresh() }
            }
        }
    }

    @ViewBuilder private func content(_ columns: Columns) -> some View {
        if atStart {
            StartView(library: library, features: services.features, choose: { picking = true },
                      showResults: { panel = .results })
        } else if columns == .stack {
            NavigationStack {
                pageList(columns)
                    .navigationDestination(isPresented: $reading) {
                        reader(ListButton(stacked: true, shown: false) { reading = false })
                            .navigationBarBackButtonHidden()
                    }
            }
        } else if columns == .beside {
            split(columns).navigationSplitViewStyle(.balanced)
        } else {
            split(columns).navigationSplitViewStyle(.prominentDetail)
        }
    }

    private func split(_ columns: Columns) -> some View {
        NavigationSplitView(columnVisibility: $visibility) {
            pageList(columns)
                .navigationSplitViewColumnWidth(300)
                .toolbar(removing: .sidebarToggle)
        } detail: {
            NavigationStack {
                reader(ListButton(shown: visibility != .detailOnly) { toggleList(columns) })
            }
        }
    }

    private func pageList(_ columns: Columns) -> some View {
        PageList(library: library, model: list, features: services.features, alone: columns == .stack,
                 searching: $searching, chooseFolder: { picking = true }) { path in
            library.open(path)
            if columns == .stack {
                reading = true
            } else if columns == .over {
                setList(.detailOnly)
            }
        }
        .toolbar {
            if services.recorder != nil || services.features.trial {
                ToolbarItemGroup(placement: .bottomBar) {
                    if services.recorder != nil {
                        Button("Record") { panel = .record }
                    }
                    Spacer()
                    if services.features.trial {
                        Button("Results") { panel = .results }
                    }
                }
            }
        }
    }

    private func reader(_ listButton: ListButton?) -> some View {
        ReaderView(library: library, pages: library.pages, services: services, panel: $panel,
                   listButton: listButton, chooseFolder: { picking = true })
    }

    private func setList(_ now: NavigationSplitViewVisibility) {
        var transaction = Transaction()
        transaction.disablesAnimations = reduceMotion
        withTransaction(transaction) { visibility = now }
    }

    private func toggleList(_ columns: Columns) {
        let show = visibility == .detailOnly
        setList(show ? .all : .detailOnly)
        if columns == .beside {
            listHidden = !show
        }
    }

    /// The keys that work wherever the focus is. ⌘[ and ⌘] are on their buttons.
    private func shortcuts(_ columns: Columns) -> some View {
        ZStack {
            Button("Open Another Folder") { picking = true }
                .keyboardShortcut("o")
            if !atStart {
                if columns != .stack {
                    Button("Show or Hide the Page List") { toggleList(columns) }
                        .keyboardShortcut("\\")
                }
                if services.features.find {
                    Button("Search") {
                        if columns == .stack {
                            reading = false
                        } else {
                            setList(.all)
                        }
                        searching = true
                    }
                    .keyboardShortcut("f")
                }
            }
        }
        .opacity(0)
        .accessibilityHidden(true)
    }
}
