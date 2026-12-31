package com.musicdl.app

/** Sorted line times. Empty timed lines deliberately clear the title during interludes. */
internal class Lyrics private constructor(private val lines: List<Pair<Long, String>>) {
    private fun index(ms: Long): Int {
        val at = lines.binarySearchBy(ms) { it.first }
        return if (at >= 0) at else -at - 2
    }

    fun text(ms: Long): String = lines.getOrNull(index(ms))?.second.orEmpty()
    fun next(ms: Long): Long? = lines.getOrNull(index(ms) + 1)?.first

    companion object {
        private val tag = Regex("""\[(\d{1,4}):([0-5]?\d)(?:[.:](\d{1,3}))?]""")
        private val offset = Regex("""\[offset:\s*([+-]?\d+)]""", RegexOption.IGNORE_CASE)

        fun parse(lrc: String): Lyrics {
            val shift = offset.find(lrc)?.groupValues?.get(1)?.toIntOrNull() ?: 0
            val lines = sortedMapOf<Long, String>()
            for (line in lrc.lineSequence()) {
                val tags = tag.findAll(line).toList()
                if (tags.isEmpty()) continue
                val text = line.substring(tags.last().range.last + 1).trim().take(160)
                if (text == "纯音乐 / 无歌词") continue
                for (stamp in tags) {
                    val (minutes, seconds, decimals) = stamp.destructured
                    val time = minutes.toLong() * 60000 + seconds.toLong() * 1000 +
                        decimals.padEnd(3, '0').toLong() - shift
                    if (lines[time].isNullOrBlank()) lines[time] = text
                }
            }
            return Lyrics(lines.toList())
        }
    }
}
