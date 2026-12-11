@file:OptIn(androidx.compose.material3.ExperimentalMaterial3ExpressiveApi::class)

package app.missu.ui.home

import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.DirectionsWalk
import androidx.compose.material.icons.outlined.Forum
import androidx.compose.material.icons.outlined.MenuBook
import androidx.compose.material.icons.outlined.SelfImprovement
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialShapes
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.toShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Shape
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import app.missu.R
import app.missu.ui.components.ExpressiveIconBadge
import app.missu.ui.components.PageTopBar
import app.missu.ui.components.pressScale

@Composable
fun SupportScreen(
    onOpenArticle: (() -> Unit)?,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier.fillMaxSize()) {
        PageTopBar(title = stringResource(R.string.support_title), onBack = onBack)
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 8.dp, bottom = 40.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "intro") {
                Surface(
                    shape = MaterialTheme.shapes.extraLarge,
                    color = MaterialTheme.colorScheme.tertiaryContainer,
                    modifier = Modifier.fillMaxWidth().padding(bottom = 4.dp),
                ) {
                    Column(
                        modifier = Modifier.padding(22.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = stringResource(R.string.support_page_title),
                            style = MaterialTheme.typography.headlineSmall,
                            color = MaterialTheme.colorScheme.onTertiaryContainer,
                        )
                        Text(
                            text = stringResource(R.string.support_intro),
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onTertiaryContainer.copy(alpha = 0.85f),
                        )
                    }
                }
            }
            item(key = "body") {
                SupportOption(
                    icon = Icons.Outlined.SelfImprovement,
                    badgeShape = MaterialShapes.Clover4Leaf.toShape(),
                    badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                    badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                    title = stringResource(R.string.support_body_title),
                    body = stringResource(R.string.support_body_text),
                )
            }
            item(key = "environment") {
                SupportOption(
                    icon = Icons.Outlined.DirectionsWalk,
                    badgeShape = MaterialShapes.Sunny.toShape(),
                    badgeContainer = MaterialTheme.colorScheme.tertiaryContainer,
                    badgeContent = MaterialTheme.colorScheme.onTertiaryContainer,
                    title = stringResource(R.string.support_environment_title),
                    body = stringResource(R.string.support_environment_text),
                )
            }
            item(key = "contact") {
                SupportOption(
                    icon = Icons.Outlined.Forum,
                    badgeShape = MaterialShapes.Cookie9Sided.toShape(),
                    badgeContainer = MaterialTheme.colorScheme.primaryContainer,
                    badgeContent = MaterialTheme.colorScheme.onPrimaryContainer,
                    title = stringResource(R.string.support_contact_title),
                    body = stringResource(R.string.support_contact_text),
                )
            }
            item(key = "reading") {
                SupportOption(
                    icon = Icons.Outlined.MenuBook,
                    badgeShape = MaterialShapes.Arch.toShape(),
                    badgeContainer = MaterialTheme.colorScheme.secondaryContainer,
                    badgeContent = MaterialTheme.colorScheme.onSecondaryContainer,
                    title = stringResource(R.string.support_read_title),
                    body = stringResource(R.string.support_read_text),
                    onClick = onOpenArticle,
                )
            }
            item(key = "note") {
                Text(
                    text = stringResource(R.string.support_note),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 6.dp),
                )
            }
        }
    }
}

@Composable
private fun SupportOption(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    body: String,
    onClick: (() -> Unit)? = null,
) {
    if (onClick == null) {
        Surface(
            modifier = Modifier.fillMaxWidth(),
            shape = MaterialTheme.shapes.largeIncreased,
            color = MaterialTheme.colorScheme.surfaceContainer,
        ) {
            SupportOptionContent(icon, badgeShape, badgeContainer, badgeContent, title, body, actionable = false)
        }
    } else {
        val interactionSource = remember { MutableInteractionSource() }
        Surface(
            onClick = onClick,
            interactionSource = interactionSource,
            modifier = Modifier.fillMaxWidth().pressScale(interactionSource),
            shape = MaterialTheme.shapes.largeIncreased,
            color = MaterialTheme.colorScheme.surfaceContainerHigh,
        ) {
            SupportOptionContent(icon, badgeShape, badgeContainer, badgeContent, title, body, actionable = true)
        }
    }
}

@Composable
private fun SupportOptionContent(
    icon: ImageVector,
    badgeShape: Shape,
    badgeContainer: Color,
    badgeContent: Color,
    title: String,
    body: String,
    actionable: Boolean,
) {
    Row(
        modifier = Modifier.padding(18.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        ExpressiveIconBadge(
            icon = icon,
            shape = badgeShape,
            containerColor = badgeContainer,
            contentColor = badgeContent,
        )
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.titleMedium,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = body,
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (actionable) {
            Icon(
                imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
