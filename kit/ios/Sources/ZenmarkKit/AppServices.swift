import Combine

/// What an app has one of, however many windows it has: one player, so that two
/// windows never speak at once, and one recorder.
@MainActor
final class AppServices: ObservableObject {
    static let shared = AppServices(features: Features(Engine.info.features))

    let features: Features
    let results: TrialResults
    /// Nil without the listen feature.
    let reader: Reader?
    /// Nil without the capture feature, so the microphone is never asked for.
    let recorder: Recorder?

    private var watching: AnyCancellable?

    init(features: Features, folders: DataFolders = .current) {
        self.features = features
        let results = TrialResults()
        self.results = results
        reader = features.listen ? Reader(results: results) : nil
        recorder = features.capture ? Recorder(results: results, folders: folders) : nil
        // The screens show the player's state, so its changes are passed on.
        watching = reader?.objectWillChange.sink { [weak self] _ in
            self?.objectWillChange.send()
        }
    }
}
