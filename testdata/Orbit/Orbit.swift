import SwiftUI
@main
struct Orbit: App {
    var body: some Scene {
        WindowGroup {
            VStack {
                Image(systemName: "checkmark.circle.fill").font(.largeTitle)
                Text("Orbit is running").font(.title)
            }.foregroundStyle(.green)
        }
    }
}
