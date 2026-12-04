package app.missu.ui.reminder

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import app.missu.R
import app.missu.ui.home.HomeIntroContent

@Composable
fun ContinuousUsageReminder(
    state: ContinuousReminderUiState,
    intro: HomeIntroContent,
    onContinue: () -> Unit,
    onDismissSession: () -> Unit,
    onHome: () -> Unit,
) {
    if (!state.visible) return
    Dialog(onDismissRequest = onContinue) {
        Surface(
            shape = MaterialTheme.shapes.extraLarge,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
        ) {
            Column(
                modifier = Modifier.fillMaxWidth().padding(24.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = stringResource(intro.titleRes),
                    style = MaterialTheme.typography.titleLarge,
                )
                Text(
                    text = stringResource(R.string.reminder_usage, state.usedMinutes),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = stringResource(intro.bodyRes),
                    style = MaterialTheme.typography.bodyMedium,
                )
                FilledTonalButton(onClick = onHome, modifier = Modifier.fillMaxWidth()) {
                    Text(stringResource(R.string.reminder_home))
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                ) {
                    TextButton(onClick = onContinue) { Text(stringResource(R.string.reminder_continue)) }
                    TextButton(onClick = onDismissSession) {
                        Text(stringResource(R.string.reminder_dismiss_session))
                    }
                }
            }
        }
    }
}
