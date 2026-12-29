class AppsFactory < Formula
  desc "Run Apple app checks and plan App Store Connect releases"
  homepage "https://therahulgoel.github.io/apps-factory/"
  license "MIT"
  head "https://github.com/therahulgoel/apps-factory.git", branch: "main"

  depends_on "go" => :build
  depends_on :macos
  depends_on xcode: :build

  def install
    system "go", "build", *std_go_args, "."
  end

  test do
    assert_match "apps-factory v", shell_output("#{bin}/apps-factory version")
    system bin/"apps-factory", "init", "--dir", testpath
    assert_path_exists testpath/"apps-factory.json"
  end
end
