# Template for your personal Homebrew tap repository (e.g. github.com/<you>/homebrew-tap)
# Save as: Casks/drydock.rb
cask "drydock" do
  arch arm: "arm64", intel: "amd64"

  version "0.1.0"
  sha256 arm:   "REPLACE_WITH_ARM64_SHA256",
         intel: "REPLACE_WITH_AMD64_SHA256"

  url "https://github.com/<YOUR_GITHUB_USER>/drydock/releases/download/v#{version}/drydock-darwin-#{arch}.zip"
  name "Drydock"
  desc "Lightweight, open-source desktop client for Docker and Colima"
  homepage "https://github.com/<YOUR_GITHUB_USER>/drydock"

  app "drydock.app", target: "Drydock.app"

  # Removes macOS quarantine attribute so unsigned open-source builds open cleanly
  postflight do
    system_command "/usr/bin/xattr", args: ["-cr", "#{appdir}/Drydock.app"]
  end

  zap trash: [
    "~/.config/drydock",
  ]
end
