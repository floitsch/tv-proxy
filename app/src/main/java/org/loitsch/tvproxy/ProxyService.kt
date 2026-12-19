package org.loitsch.tvproxy

import android.app.*
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import android.os.Handler
import android.os.Looper
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.concurrent.Executors

class ProxyService : Service() {
    enum class Phase { OFF, CONNECTING, ON, STOPPING, ERROR }
    data class State(val phase: Phase, val message: String)

    companion object {
        init { System.loadLibrary("proxy") }
        // All transitions and UI callbacks run on the main thread.
        val listeners = mutableSetOf<(State) -> Unit>()
        var state = State(Phase.OFF, "Sharing is off")
            private set(value) {
                field = value
                listeners.forEach { it(value) }
            }
        private val worker = Executors.newSingleThreadExecutor()
    }

    private external fun startNative(ip: String, index: Int, url: String, key: String, profile: String, compat: Boolean): String
    private external fun stopNative()
    private val multicast by lazy { getSystemService(WifiManager::class.java).createMulticastLock("tvproxy") }
    private var current = 0

    private fun notification(message: String): Notification {
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        return Notification.Builder(this, "sharing")
            .setSmallIcon(android.R.drawable.ic_media_play)
            .setContentTitle("TV Proxy").setContentText(message)
            .setOngoing(true).setContentIntent(open).build()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val notifications = getSystemService(NotificationManager::class.java)
        notifications.createNotificationChannel(NotificationChannel("sharing", "Sharing", NotificationManager.IMPORTANCE_LOW))
        current = startId
        state = State(Phase.CONNECTING, "Connecting to Jellyfin…")
        startForeground(1, notification(state.message))
        if (!multicast.isHeld) multicast.acquire()
        val p = getSharedPreferences("proxy", MODE_PRIVATE)
        val network = getSystemService(ConnectivityManager::class.java)
        val vpn = network.getNetworkCapabilities(network.activeNetwork)
            ?.hasTransport(NetworkCapabilities.TRANSPORT_VPN) == true
        android.util.Log.i("TVProxy", "Default network reports VPN=$vpn")
        val wifi = network.allNetworks.firstOrNull {
            val caps = network.getNetworkCapabilities(it)
            caps?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true &&
                caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
        }?.let { network.getLinkProperties(it) }
        val ip = wifi?.linkAddresses?.map { it.address }?.filterIsInstance<Inet4Address>()?.firstOrNull()
        worker.execute {
            val index = runCatching { NetworkInterface.getByName(wifi?.interfaceName)?.index }.getOrNull()
            val result = startNative(ip?.hostAddress.orEmpty(), index ?: 0,
                p.getString("url", "").orEmpty(), p.getString("key", "").orEmpty(),
                "", p.getBoolean("compat", false))
            Handler(Looper.getMainLooper()).post {
                if (current == startId) {
                    if (result.startsWith("Error:")) {
                        android.util.Log.w("TVProxy", "Sharing failed to start")
                        state = State(Phase.ERROR, result)
                        stopSelf(startId)
                    } else {
                        state = State(Phase.ON, result)
                        notifications.notify(1, notification(result))
                    }
                }
            }
        }
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        current = 0
        if (multicast.isHeld) multicast.release()
        val stopping = State(Phase.STOPPING, "Stopping sharing…")
        if (state.phase != Phase.ERROR) state = stopping
        worker.execute {
            stopNative()
            Handler(Looper.getMainLooper()).post {
                if (state === stopping) state = State(Phase.OFF, "Sharing is off")
            }
        }
        super.onDestroy()
    }
    override fun onBind(intent: Intent?) = null
}
