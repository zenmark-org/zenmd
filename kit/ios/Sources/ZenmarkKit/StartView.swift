import SwiftUI

/// What the start screen offers.
enum StartAction: Equatable {
    case open, demo, results
}

/// No folder open: the mark, one line, and one button in the centre.
struct StartView: View {
    @ObservedObject var library: Library
    let features: Features
    let choose: () -> Void
    let showResults: () -> Void

    static func actions(features: Features) -> [StartAction] {
        features.trial ? [.open, .demo, .results] : [.open]
    }

    var body: some View {
        VStack(spacing: 24) {
            ZenMark()
                .frame(width: 112, height: 112)
                .accessibilityHidden(true)
            Text("Read a folder of Markdown pages")
                .font(.title3)
                .foregroundStyle(.secondary)
                .multilineTextAlignment(.center)
            Button(action: choose) {
                Text("Open a Folder")
                    .foregroundStyle(Color(.systemBackground))
                    .padding(.horizontal, 12)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            if let message = library.unreachableMessage {
                VStack(spacing: 8) {
                    Text(message)
                        .multilineTextAlignment(.center)
                    HStack {
                        Button("Try Again") { Task { await library.tryAgain() } }
                        Button("Choose Again", action: choose)
                    }
                    .buttonStyle(.bordered)
                }
            } else if let error = library.error {
                Text(error)
                    .multilineTextAlignment(.center)
            }
            if features.trial {
                HStack {
                    Button("Open the Demo") { Task { await library.openDemo() } }
                    Button("Results", action: showResults)
                }
            }
        }
        .padding()
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

/// The Zenmark mark, as build/appicon.icon draws it: ink and paper, so that dark is its inversion.
struct ZenMark: View {
    var body: some View {
        Canvas { context, size in
            let scale = min(size.width, size.height) / 620
            context.translateBy(x: size.width / 2, y: size.height / 2)
            context.scaleBy(x: scale, y: scale)
            let ink = GraphicsContext.Shading.color(.primary)
            let paper = GraphicsContext.Shading.color(Color(.systemBackground))
            let circle = Path(ellipseIn: CGRect(x: -290, y: -290, width: 580, height: 580))
            context.fill(circle, with: paper)

            var half = Path()
            half.addArc(center: .zero, radius: 290, startAngle: .degrees(-90), endAngle: .degrees(90), clockwise: false)
            half.addArc(center: CGPoint(x: 0, y: 145), radius: 145, startAngle: .degrees(90), endAngle: .degrees(270),
                        clockwise: false)
            half.addArc(center: CGPoint(x: 0, y: -145), radius: 145, startAngle: .degrees(90), endAngle: .degrees(270),
                        clockwise: true)
            half.closeSubpath()
            context.fill(half, with: ink)
            context.stroke(circle, with: ink, lineWidth: 26)

            // # for Markdown
            var hash = Path()
            for x in [-34.0, 4.0] {
                hash.addLines([CGPoint(x: x + 10, y: -48), CGPoint(x: x + 24, y: -48),
                               CGPoint(x: x + 14, y: 48), CGPoint(x: x, y: 48)])
                hash.closeSubpath()
            }
            hash.addRoundedRect(in: CGRect(x: -46, y: -22, width: 88, height: 13), cornerSize: CGSize(width: 2, height: 2))
            hash.addRoundedRect(in: CGRect(x: -50, y: 9, width: 88, height: 13), cornerSize: CGSize(width: 2, height: 2))
            context.fill(hash.offsetBy(dx: -25, dy: -135), with: ink)

            // </> for code
            var code = Path()
            code.addLines([CGPoint(x: -42, y: -26), CGPoint(x: -72, y: 0), CGPoint(x: -42, y: 26)])
            code.move(to: CGPoint(x: 12, y: -34))
            code.addLine(to: CGPoint(x: -12, y: 34))
            code.addLines([CGPoint(x: 42, y: -26), CGPoint(x: 72, y: 0), CGPoint(x: 42, y: 26)])
            context.stroke(code.offsetBy(dx: 30, dy: 140), with: paper,
                           style: StrokeStyle(lineWidth: 15, lineCap: .round, lineJoin: .round))
        }
    }
}
