package ferogram

import com.sun.jna.Library
import com.sun.jna.Pointer
import com.sun.jna.Structure

@Structure.FieldOrder("data", "len", "cap")
open class FgBuf : Structure() {
    @JvmField var data: Pointer? = null
    @JvmField var len: Long = 0
    @JvmField var cap: Long = 0

    fun bytes(): ByteArray = data?.getByteArray(0, len.toInt()) ?: ByteArray(0)
    fun text(): String = String(bytes(), Charsets.UTF_8)
}

interface FgLib : Library {
    fun fg_abi_version(): Int
    fun fg_version(): String
    fun fg_last_error_code(): Int
    fun fg_last_rpc_code(): Int
    fun fg_last_error_message(): String
    fun fg_buf_free(buf: FgBuf)
    fun fg_client_new(configJson: String, out: com.sun.jna.ptr.PointerByReference): Int
    fun fg_connect(client: Pointer): Int
    fun fg_shutdown(client: Pointer): Int
    fun fg_client_free(client: Pointer)
    fun fg_call(client: Pointer, method: String, argsJson: String?, out: FgBuf): Int
    fun fg_invoke(client: Pointer, req: ByteArray, reqLen: Long, out: FgBuf): Int
    fun fg_next_update(client: Pointer, timeoutMs: Long, out: FgBuf): Int
    fun fg_tl_encode(functionJson: String, out: FgBuf): Int
    fun fg_tl_decode(function: String, data: ByteArray, len: Long, out: FgBuf): Int
}

internal const val EXPECTED_ABI = 1

internal fun checkAbi(actual: Int, expected: Int = EXPECTED_ABI) {
    check(actual == expected) {
        "library ABI is $actual, this binding needs $expected; use a matching ferogram-ffi release"
    }
}

internal object NativeLib {
    private val cache = HashMap<String, FgLib>()

    /**
     * Loads the library from [path], the FEROGRAM_LIB environment variable, or the
     * bundled copy (JNA extracts it from the jar).
     */
    @Synchronized
    fun load(path: String?): FgLib {
        System.setProperty("jna.encoding", "UTF-8")
        val name = path ?: System.getenv("FEROGRAM_LIB") ?: "ferogram_ffi"
        return cache.getOrPut(name) {
            val lib = com.sun.jna.Native.load(name, FgLib::class.java)
            checkAbi(lib.fg_abi_version())
            lib
        }
    }
}
