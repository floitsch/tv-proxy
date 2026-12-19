package org.loitsch.tvproxy

import android.app.Activity
import android.content.res.ColorStateList
import android.graphics.Color
import android.graphics.Typeface
import android.view.Gravity
import android.view.View
import org.loitsch.tvproxy.ProxyService.Phase
import android.content.Intent
import android.os.Bundle
import android.text.InputType
import android.view.WindowManager
import android.widget.*

class MainActivity : Activity() {
    private val prefs by lazy { getSharedPreferences("proxy", MODE_PRIVATE) }
    private lateinit var status: TextView
    private lateinit var toggle: Button

    private fun render(state: ProxyService.State) {
        val active = state.phase == Phase.ON
        val busy = state.phase == Phase.CONNECTING || state.phase == Phase.STOPPING
        val green = Color.rgb(0, 105, 78)
        val red = Color.rgb(169, 40, 35)
        status.text = state.message
        status.setTextColor(when (state.phase) {
            Phase.ON -> green
            Phase.ERROR -> red
            else -> Color.DKGRAY
        })
        toggle.text = when (state.phase) {
            Phase.ON -> "Stop sharing"
            Phase.CONNECTING -> "Starting…"
            Phase.STOPPING -> "Stopping…"
            else -> "Start sharing"
        }
        toggle.isEnabled = !busy
        toggle.backgroundTintList = ColorStateList.valueOf(
            if (busy) Color.DKGRAY else if (active) red else green
        )
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        val pad = (24 * resources.displayMetrics.density).toInt()
        val column = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(pad, pad * 2, pad, pad)
        }
        fun label(value: String, size: Float = 16f) = TextView(this).apply {
            text = value
            textSize = size
            setPadding(0, 24, 0, 16)
            column.addView(this)
        }
        fun field(name: String, hintText: String, type: Int) = EditText(this).apply {
            hint = hintText
            inputType = InputType.TYPE_CLASS_TEXT or type
            setSingleLine()
            setText(prefs.getString(name, ""))
            column.addView(this)
        }
        label("TV Proxy", 32f)
        label("Jellyfin server")
        val url = field("url", "http://192.168.1.10:8096", InputType.TYPE_TEXT_VARIATION_URI)
        val key = field("key", "API key", InputType.TYPE_TEXT_VARIATION_PASSWORD)
        val compatible = CheckBox(this).apply {
            text = "Compatibility mode · 720p H.264 and stereo AAC (no seeking)"
            isChecked = prefs.getBoolean("compat", false)
            column.addView(this)
        }
        label("Anyone on this Wi-Fi can browse and play your movies and TV shows while sharing is on. Changes apply on start.")
        status = TextView(this).apply {
            gravity = Gravity.CENTER
            textSize = 18f
            setTypeface(typeface, Typeface.BOLD)
            accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
            setPadding(0, 0, 0, pad / 3)
        }
        toggle = Button(this).apply {
            isAllCaps = false
            textSize = 18f
            setTextColor(Color.WHITE)
            minHeight = pad * 5 / 2
            setOnClickListener {
                isEnabled = false
                val service = Intent(this@MainActivity, ProxyService::class.java)
                if (ProxyService.state.phase == Phase.ON) {
                    if (!stopService(service)) render(ProxyService.state)
                } else {
                    prefs.edit().putString("url", url.text.toString().trim())
                        .putString("key", key.text.toString().trim())
                        .putBoolean("compat", compatible.isChecked).apply()
                    startForegroundService(service)
                }
            }
        }
        val controls = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.WHITE)
            elevation = pad / 3f
            setPadding(pad, pad / 2, pad, pad / 2)
            addView(status)
            addView(toggle)
        }
        setContentView(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setOnApplyWindowInsetsListener { _, insets ->
                val bars = insets.getInsets(android.view.WindowInsets.Type.systemBars() or
                    android.view.WindowInsets.Type.ime())
                setPadding(bars.left, bars.top, bars.right, bars.bottom)
                insets
            }
            addView(ScrollView(context).apply { addView(column) },
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f))
            addView(controls)
        })
    }

    override fun onStart() {
        super.onStart()
        ProxyService.listeners.add(::render)
        render(ProxyService.state)
    }

    override fun onStop() {
        ProxyService.listeners.remove(::render)
        super.onStop()
    }
}
