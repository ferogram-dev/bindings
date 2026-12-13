@file:JvmName("JsonObjects")

package ferogram

import java.util.Base64

typealias JsonObject = Map<String, Any?>

/** Minimal JSON reader and writer. Objects are Maps, arrays are Lists, integers are Long. */
object Json {
    @JvmStatic
    fun parse(text: String): Any? {
        val p = Parser(text)
        try {
            p.skip()
            val v = p.value()
            p.skip()
            if (p.i != text.length) p.fail("trailing data")
            return v
        } catch (e: IndexOutOfBoundsException) {
            throw IllegalArgumentException("unexpected end of JSON")
        }
    }

    @JvmStatic
    fun stringify(value: Any?): String {
        val sb = StringBuilder()
        write(sb, value)
        return sb.toString()
    }

    private fun write(sb: StringBuilder, v: Any?) {
        when (v) {
            null -> sb.append("null")
            is String -> quote(sb, v)
            is Boolean, is Int, is Long, is Short, is Byte -> sb.append(v.toString())
            is Double -> sb.append(if (v.isFinite()) v.toString() else "null")
            is Float -> sb.append(if (v.isFinite()) v.toString() else "null")
            is Number -> sb.append(v.toString())
            is ByteArray -> quote(sb, Base64.getEncoder().encodeToString(v))
            is Map<*, *> -> {
                sb.append('{')
                var first = true
                for ((k, x) in v) {
                    if (!first) sb.append(',')
                    first = false
                    quote(sb, k.toString())
                    sb.append(':')
                    write(sb, x)
                }
                sb.append('}')
            }
            is Iterable<*> -> {
                sb.append('[')
                var first = true
                for (x in v) {
                    if (!first) sb.append(',')
                    first = false
                    write(sb, x)
                }
                sb.append(']')
            }
            is Array<*> -> write(sb, v.toList())
            else -> quote(sb, v.toString())
        }
    }

    private fun quote(sb: StringBuilder, s: String) {
        sb.append('"')
        for (c in s) {
            when {
                c == '"' -> sb.append("\\\"")
                c == '\\' -> sb.append("\\\\")
                c == '\n' -> sb.append("\\n")
                c == '\r' -> sb.append("\\r")
                c == '\t' -> sb.append("\\t")
                c < ' ' -> sb.append(String.format("\\u%04x", c.toInt()))
                else -> sb.append(c)
            }
        }
        sb.append('"')
    }

    private class Parser(val s: String) {
        var i = 0

        fun fail(msg: String): Nothing = throw IllegalArgumentException("$msg at $i")

        fun skip() {
            while (i < s.length && s[i].isWhitespace()) i++
        }

        fun value(): Any? {
            val c = s[i]
            return when {
                c == '{' -> obj()
                c == '[' -> arr()
                c == '"' -> str()
                c == 't' -> lit("true", true)
                c == 'f' -> lit("false", false)
                c == 'n' -> lit("null", null)
                c == '-' || c in '0'..'9' -> num()
                else -> fail("unexpected '$c'")
            }
        }

        fun lit(word: String, v: Any?): Any? {
            if (!s.startsWith(word, i)) fail("bad literal")
            i += word.length
            return v
        }

        fun obj(): Map<String, Any?> {
            i++
            val m = LinkedHashMap<String, Any?>()
            skip()
            if (s[i] == '}') {
                i++
                return m
            }
            while (true) {
                skip()
                if (s[i] != '"') fail("expected a key")
                val k = str()
                skip()
                if (s[i] != ':') fail("expected ':'")
                i++
                skip()
                m[k] = value()
                skip()
                when (s[i]) {
                    ',' -> i++
                    '}' -> {
                        i++
                        return m
                    }
                    else -> fail("expected ',' or '}'")
                }
            }
        }

        fun arr(): List<Any?> {
            i++
            val l = ArrayList<Any?>()
            skip()
            if (s[i] == ']') {
                i++
                return l
            }
            while (true) {
                skip()
                l.add(value())
                skip()
                when (s[i]) {
                    ',' -> i++
                    ']' -> {
                        i++
                        return l
                    }
                    else -> fail("expected ',' or ']'")
                }
            }
        }

        fun str(): String {
            i++
            val sb = StringBuilder()
            while (true) {
                val c = s[i++]
                when (c) {
                    '"' -> return sb.toString()
                    '\\' -> {
                        when (val e = s[i++]) {
                            '"' -> sb.append('"')
                            '\\' -> sb.append('\\')
                            '/' -> sb.append('/')
                            'b' -> sb.append('\b')
                            'f' -> sb.append('\u000c')
                            'n' -> sb.append('\n')
                            'r' -> sb.append('\r')
                            't' -> sb.append('\t')
                            'u' -> {
                                sb.append(s.substring(i, i + 4).toInt(16).toChar())
                                i += 4
                            }
                            else -> fail("bad escape '\\$e'")
                        }
                    }
                    else -> sb.append(c)
                }
            }
        }

        fun num(): Any {
            val start = i
            while (i < s.length && (s[i] == '-' || s[i] == '+' || s[i] == '.' ||
                        s[i] == 'e' || s[i] == 'E' || s[i] in '0'..'9')) i++
            val t = s.substring(start, i)
            if (t.contains('.') || t.contains('e') || t.contains('E')) return t.toDouble()
            return t.toLongOrNull() ?: t.toDouble()
        }
    }
}

@Suppress("UNCHECKED_CAST")
fun JsonObject.obj(key: String): JsonObject? = this[key] as? Map<String, Any?>

@Suppress("UNCHECKED_CAST")
fun JsonObject.list(key: String): List<Any?>? = this[key] as? List<Any?>

fun JsonObject.str(key: String): String? = this[key] as? String

@JvmName("longOf")
fun JsonObject.long(key: String): Long? {
    val v = this[key]
    return (v as? Number)?.toLong() ?: (v as? String)?.toLongOrNull()
}

@JvmName("intOf")
fun JsonObject.int(key: String): Int? = long(key)?.toInt()

fun JsonObject.bool(key: String): Boolean? = this[key] as? Boolean
