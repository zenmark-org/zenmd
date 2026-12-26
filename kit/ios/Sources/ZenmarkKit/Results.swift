import Combine
import Darwin
import Foundation
import UIKit

/// The app process's memory. WebKit's processes are counted apart by iOS and are not in it.
struct MemoryUse {
    let footprint: UInt64
    let peak: UInt64

    static func current() -> MemoryUse? {
        var info = task_vm_info_data_t()
        var count = mach_msg_type_number_t(MemoryLayout<task_vm_info_data_t>.size / MemoryLayout<integer_t>.size)
        let result = withUnsafeMutablePointer(to: &info) { pointer in
            pointer.withMemoryRebound(to: integer_t.self, capacity: Int(count)) {
                task_info(mach_task_self_, task_flavor_t(TASK_VM_INFO), $0, &count)
            }
        }
        guard result == KERN_SUCCESS else { return nil }
        return MemoryUse(footprint: UInt64(info.phys_footprint),
                         peak: UInt64(max(0, info.ledger_phys_footprint_peak)))
    }
}

/// The numbers of the five trial points, kept across restarts.
@MainActor
final class TrialResults: ObservableObject {
    private let defaults = UserDefaults.standard

    @Published private(set) var lines: [String: String]
    private var lockedSeconds: Double
    private var interruptions: Int
    private var slowestLoad: Int

    init() {
        lines = defaults.dictionary(forKey: "trialLines") as? [String: String] ?? [:]
        lockedSeconds = defaults.double(forKey: "trialLockedSeconds")
        interruptions = defaults.integer(forKey: "trialInterruptions")
        slowestLoad = defaults.integer(forKey: "trialSlowestLoad")
    }

    private func set(_ key: String, _ value: String) {
        lines[key] = value
        defaults.set(lines, forKey: "trialLines")
    }

    func setFolder(_ report: FolderMirror.Report, restored: Bool) {
        set("folder_opened_from", restored ? "saved bookmark (after a restart)" : "the folder picker")
        set("folder_files", "\(report.copied + report.unchanged) (copied now \(report.copied), "
            + "downloaded from the cloud \(report.downloaded), failed \(report.failed.count))")
    }

    func setPageLoad(milliseconds: Int, path: String) {
        set("page_load_ms", "\(milliseconds) (\(path))")
        if milliseconds > slowestLoad {
            slowestLoad = milliseconds
            defaults.set(slowestLoad, forKey: "trialSlowestLoad")
            set("page_load_ms_slowest", "\(milliseconds) (\(path))")
        }
    }

    func addLocked(seconds: Double) {
        lockedSeconds += seconds
        defaults.set(lockedSeconds, forKey: "trialLockedSeconds")
        set("minutes_listened_in_background", String(format: "%.1f", lockedSeconds / 60))
    }

    func addInterruption() {
        interruptions += 1
        defaults.set(interruptions, forKey: "trialInterruptions")
        set("listen_interruptions", "\(interruptions)")
    }

    func setTranscription(seconds: Double, audioSeconds: Double, module: String) {
        set("transcription_seconds", String(format: "%.1f", seconds))
        set("recording_seconds", String(format: "%.0f", audioSeconds))
        set("transcription_module", module)
    }

    /// The text to paste back, with the memory as it is now.
    func report() -> String {
        var all = lines
        if let memory = MemoryUse.current() {
            all["app_memory_mb_now"] = String(memory.footprint / 1_048_576)
            all["app_memory_mb_peak"] = String(memory.peak / 1_048_576)
        }
        all["device"] = "\(UIDevice.current.model), iOS \(UIDevice.current.systemVersion)"
        return all.keys.sorted().map { "\($0): \(all[$0] ?? "")" }.joined(separator: "\n")
    }

    func reset() {
        lines = [:]
        lockedSeconds = 0
        interruptions = 0
        slowestLoad = 0
        for key in ["trialLines", "trialLockedSeconds", "trialInterruptions", "trialSlowestLoad"] {
            defaults.removeObject(forKey: key)
        }
    }
}
