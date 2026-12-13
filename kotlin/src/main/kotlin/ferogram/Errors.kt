package ferogram

open class FerogramException(val code: Int, val rpcCode: Int, message: String) :
    RuntimeException("$message (code $code, rpc $rpcCode)")

class RpcException(code: Int, rpcCode: Int, message: String) :
    FerogramException(code, rpcCode, message) {
    /** Seconds Telegram asked us to wait, for FLOOD_WAIT errors. */
    val floodWait: Int?
        get() = Regex("FLOOD_WAIT\\D*(\\d+)").find(message ?: "")?.groupValues?.get(1)?.toInt()
}

class AuthException(code: Int, rpcCode: Int, message: String) :
    FerogramException(code, rpcCode, message)

class NotConnectedException(code: Int, rpcCode: Int, message: String) :
    FerogramException(code, rpcCode, message)

class ClosedException(code: Int, rpcCode: Int, message: String) :
    FerogramException(code, rpcCode, message)

internal fun makeException(code: Int, rpcCode: Int, message: String): FerogramException = when (code) {
    -3 -> RpcException(code, rpcCode, message)
    -9 -> AuthException(code, rpcCode, message)
    -6 -> NotConnectedException(code, rpcCode, message)
    -7 -> ClosedException(code, rpcCode, message)
    else -> FerogramException(code, rpcCode, message)
}
