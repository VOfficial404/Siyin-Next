// MyGo cross-platform build & shipping configuration (Windows, macOS, Linux, iOS, Android, Web)
export default {
  name: "Siyin-Next",
  displayName: "祀音 · Siyin-Next",
  identifier: "io.github.vofficial404.siyin-next",
  version: "0.1.0",
  entry: "./cmd/siyin-app",
  nativeUI: true,
  icon: "./assets/logo.png",
  windows: {
    icon: "./assets/icons/si-voice.ico",
  },
  ios: {
    bundleIdentifier: "io.github.vofficial404.siyin-next",
    minimumOSVersion: "16.0",
  },
  android: {
    applicationId: "io.github.vofficial404.siyinnext",
    minSdk: 24,
  },
  web: {
    title: "祀音 · Siyin-Next",
  },
};
