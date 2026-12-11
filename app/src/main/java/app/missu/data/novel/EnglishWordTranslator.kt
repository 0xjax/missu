package app.missu.data.novel

import com.google.mlkit.common.model.RemoteModelManager
import com.google.mlkit.nl.translate.TranslateLanguage
import com.google.mlkit.nl.translate.TranslateRemoteModel
import com.google.mlkit.nl.translate.Translation
import com.google.mlkit.nl.translate.TranslatorOptions
import kotlinx.coroutines.tasks.await

class EnglishWordTranslator {
    private val translator = Translation.getClient(
        TranslatorOptions.Builder()
            .setSourceLanguage(TranslateLanguage.ENGLISH)
            .setTargetLanguage(TranslateLanguage.CHINESE)
            .build(),
    )

    suspend fun isReady(): Boolean {
        val models = RemoteModelManager.getInstance()
            .getDownloadedModels(TranslateRemoteModel::class.java)
            .await()
            .map { it.language }
            .toSet()
        return TranslateLanguage.ENGLISH in models && TranslateLanguage.CHINESE in models
    }

    suspend fun downloadModels() {
        translator.downloadModelIfNeeded().await()
    }

    suspend fun translate(word: String): String = translator.translate(word).await()

    fun close() {
        translator.close()
    }
}
