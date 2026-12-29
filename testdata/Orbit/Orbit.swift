import SwiftUI

@main
struct Orbit: App {
    var body: some Scene {
        WindowGroup {
            VStack(spacing: 20) {
                if CommandLine.arguments.contains("-ShowStats") {
                    Image(systemName: "chart.bar.fill").font(.largeTitle)
                    Text("3 completed sessions").font(.title)
                    Text("Sample data").foregroundStyle(.secondary)
                } else {
                    Image(systemName: "checkmark.circle.fill").font(.largeTitle)
                    Text("Orbit is running").font(.title)
                }
            }.foregroundStyle(.green)
        }
    }
}
