package io.github.madagaga.edrive

import androidx.core.content.FileProvider

/** A class of its own, so that the manifest entry cannot clash with the FileProvider of a plugin. */
class UpdateFileProvider : FileProvider()
