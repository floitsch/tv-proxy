# TV Proxy

Share Jellyfin movies and TV shows over Wi-Fi. Only use this prototype on a trusted network. Anyone who can reach the phone on the LAN can browse and stream the videos while sharing is active.

## Try it

1. Connect the phone and TV to the same LAN with Wi-Fi client isolation off.
2. When away from home, connect using the separate WireGuard app first. Route the Jellyfin server's IPv4 address through WireGuard and leave the TV's LAN and multicast traffic local. TV Proxy uses the phone’s network and cannot verify the route. Stop sharing before disconnecting the VPN.
3. Enter the Jellyfin URL including port, for example `http://192.168.1.10:8096`, and a dedicated API key from the Jellyfin dashboard. Use an IPv4 address. The app saves the key in private Android preferences with backups disabled. Treat the key as a server-wide credential.
4. Tap **Start sharing**. Open **TV Proxy** in the TV's media browser. Browse Movies or TV Shows → series → season. The status above the button shows whether sharing is active. Tap **Stop sharing** to turn it off. Restart sharing to refresh the library or after changing Wi-Fi.
5. If direct playback fails, select compatibility mode and start sharing again. Reopen the movie on the TV. The phone requests H.264 up to 1280×720 at 4 Mbps and AAC stereo in MPEG-TS from Jellyfin. This requires server-side transcoding and a TV that accepts progressive MPEG-TS. Byte-range seeking is available only in direct mode.

## Build on Linux

Use JDK 17 or 21, Go 1.24+, Android SDK 36 and NDK 28.2.13676358. Set ANDROID_HOME and optionally ANDROID_NDK_HOME for nonstandard paths. The JNI library targets arm64 and Android 12 or later.

    ./gradlew :app:assembleDebug
    adb install -r app/build/outputs/apk/debug/app-debug.apk

Run `go test -tags offline ./backend` for the network-independent tests. The prototype implements SSDP discovery and a subset of UPnP AV. Event subscriptions, automatic format negotiation, subtitles and playback progress are not implemented. Device compatibility needs testing on the target TV.

## Diagnostics

Use `adb logcat -d -s TVProxy` for recent entries or `adb logcat -s TVProxy` to watch live. Android rotates its log buffers, so collect the log soon after reproducing the problem. The app writes no separate log file.

Look for Jellyfin HTTP responses and the library count, then DLNA discovery, browse requests and stream requests. A VPN indication describes Android's default network and does not prove that the Jellyfin route works. A stream interruption can be normal when a TV seeks or stops playback. The log omits credentials, network addresses, URLs and media titles.
