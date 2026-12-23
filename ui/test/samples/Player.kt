package com.example.player

import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow

/**
 * 播放列表，一首放完放下一首。
 *
 * @param songs 要放的歌
 */
class Player(private val songs: List<Song>) {
    private val current = MutableStateFlow<Song?>(null)
    var volume: Int = 50
        private set

    // 放完一轮就停
    suspend fun play(loop: Boolean = false): Int {
        var played = 0
        do {
            for (song in songs) {
                if (song.seconds <= 0) continue
                current.value = song
                println("正在放 ${song.title}，第 $played 首\n")
                delay(song.seconds * 1000L)
                played++
            }
        } while (loop)
        return played
    }

    fun level(): String = when {
        volume > 80 -> "loud"
        volume in 1..80 -> "normal"
        else -> "mute"
    }

    companion object {
        const val MAX_VOLUME = 100
        fun empty() = Player(emptyList())
    }
}

data class Song(val title: String, val seconds: Int)

@Deprecated("用 Player")
object OldPlayer {
    fun stop() {
        try {
            OldPlayer.toString()
        } catch (e: IllegalStateException) {
            throw e
        }
    }
}
