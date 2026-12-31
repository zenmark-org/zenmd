import XCTest
@testable import ZenmarkKit

@MainActor
final class FeatureTests: XCTestCase {
    private let everything = ["reader", "nav", "find", "listen", "capture"]

    func testFeaturesHideTheirControls() {
        let none = Features(["reader"])
        XCTAssertFalse(none.nav)
        XCTAssertFalse(none.find)
        XCTAssertFalse(none.listen)
        XCTAssertFalse(none.capture)
        let all = Features(everything)
        XCTAssertTrue(all.nav && all.find && all.listen && all.capture)
        XCTAssertNil(AppServices(features: none).reader, "no player without listen")
    }

    func testDataFolderIsPerApp() throws {
        let source = try Fixtures.temporaryFolder("source")
        let zenmark = DataFolders(app: "zenmark")
        let cookbook = DataFolders(app: "cookbook")
        let pairs = [
            (try zenmark.mirror(for: source), try cookbook.mirror(for: source)),
            (try zenmark.engine(), try cookbook.engine()),
            (try zenmark.recordings(), try cookbook.recordings()),
            (try zenmark.demo(), try cookbook.demo()),
        ]
        for (one, other) in pairs {
            XCTAssertNotEqual(one.path, other.path)
            XCTAssertTrue(one.pathComponents.contains("zenmark"), one.path)
            XCTAssertTrue(other.pathComponents.contains("cookbook"), other.path)
        }
    }

    /// Two windows have their own folder and page, and share the app's one player and recorder.
    func testOnePlayer() throws {
        let services = AppServices(features: Features(everything))
        let first = Library(services: services)
        let second = Library(services: services)
        XCTAssertNotNil(first.services.reader)
        XCTAssertTrue(first.services.reader === second.services.reader)
        XCTAssertTrue(first.services.recorder === second.services.recorder)
        first.page = "a.md"
        XCTAssertNil(second.page)
    }

    func testNoRecorderWithoutCapture() {
        XCTAssertNil(AppServices(features: Features(["reader", "nav", "find", "listen"])).recorder)
        XCTAssertNotNil(AppServices(features: Features(everything)).recorder)
    }

    func testReaderHasNoListenRecordDemoResults() throws {
        let reader = Features(["reader", "nav", "find"])
        XCTAssertFalse(reader.listen || reader.capture || reader.trial)
        XCTAssertEqual(StartView.actions(features: reader), [.open])
        let services = AppServices(features: reader)
        XCTAssertNil(services.reader)
        XCTAssertNil(services.recorder)
        XCTAssertTrue(Features(["reader", "trial"]).trial)
        try XCTSkipUnless(Engine.info.app == "zenmark", "Cookbook is the trial")
        XCTAssertEqual(Features(Engine.info.features), reader)
    }
}
