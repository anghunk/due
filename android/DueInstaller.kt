package dev.mygo

import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import androidx.core.content.FileProvider
import java.io.File

internal object DueInstaller {
    @Suppress("DEPRECATION")
    fun launch(activity: Activity?, version: String): Boolean {
        val a = activity ?: return false
        return try {
            val pm = a.packageManager
            val apk = File(a.cacheDir, "due-update.apk")
            val installed = pm.getPackageInfo(a.packageName, PackageManager.GET_SIGNATURES)
            val next = pm.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNATURES) ?: return false
            val expected = installed.signatures?.singleOrNull() ?: return false
            if (next.packageName != a.packageName || next.versionName != version ||
                next.versionCode <= installed.versionCode ||
                next.signatures?.singleOrNull() != expected) return false

            val uri = FileProvider.getUriForFile(a, a.packageName + ".mygo.files", apk)
            a.startActivity(Intent(Intent.ACTION_VIEW)
                .setDataAndType(uri, "application/vnd.android.package-archive")
                .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
            true
        } catch (_: Exception) {
            false
        }
    }
}
