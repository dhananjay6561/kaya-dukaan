package com.kayadukaan.app.ui.home

import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Stop
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import com.kayadukaan.app.R
import com.kayadukaan.app.ui.theme.Kaya
import com.kayadukaan.app.util.VoiceState

/** True when [line] can be heard in Kaya's voice: the server has it and did not say it has none. */
fun hasVoice(on: Boolean, line: String, state: VoiceState) = on && line.isNotBlank() && line !in state.none

/** Plays a reply in Kaya's voice, shows a spinner while it comes, and stops it while it plays. */
@Composable
fun VoiceButton(line: String, state: VoiceState, onToggle: (String) -> Unit, modifier: Modifier = Modifier) {
    val loading = state.loading == line
    val playing = state.playing == line
    val label = stringResource(
        when {
            loading -> R.string.voice_loading
            playing -> R.string.voice_stop
            else -> R.string.voice_play
        },
    )
    IconButton(
        onClick = { onToggle(line) },
        modifier = modifier
            .size(44.dp)
            .semantics { contentDescription = label },
    ) {
        when {
            loading -> CircularProgressIndicator(Modifier.size(18.dp), color = Kaya.Brand, strokeWidth = 2.dp)
            playing -> Icon(Icons.Filled.Stop, contentDescription = null, tint = Kaya.Brand, modifier = Modifier.size(22.dp))
            else -> Icon(Icons.AutoMirrored.Filled.VolumeUp, contentDescription = null, tint = Kaya.Muted, modifier = Modifier.size(22.dp))
        }
    }
}
