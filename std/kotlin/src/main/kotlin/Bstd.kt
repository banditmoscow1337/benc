package com.banditmoscow1337.bstd

import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.nio.CharBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import java.time.Instant

// --- Custom Exceptions ---

/** Base exception for all Bstd library errors. */
open class BstdException(message: String) : IOException(message)

/** Thrown when a varint value exceeds the expected 64-bit range during decoding. */
class BstdOverflowException(message: String = "Varint overflowed a 64-bit integer") : BstdException(message)

/** Thrown when an operation runs out of bytes in the provided buffer. */
class BstdBufferTooSmallException(message: String = "Buffer is too small for the operation") : BstdException(message)

/** Thrown when an unmarshaler of an unexpected functional type is provided. */
class BstdInvalidUnmarshalerException(message: String) : BstdException(message)

/** Thrown when a list or map is missing the expected 4-byte terminator sequence. */
class BstdInvalidTerminatorException(message: String = "Invalid or missing terminator sequence") : BstdException(message)

/** Thrown when a decode resource limit (bytes, elements, or nesting depth) is exceeded. */
class BstdDecodeLimitException(message: String = "Decode resource limit exceeded") : BstdException(message)

/** Per-operation recursion budget for nested composite decoders. */
class DecodeDepth(private val maxDepth: Int = Bstd.MAX_DECODE_DEPTH) {
    private var depth: Int = 0

    init {
        require(maxDepth > 0) { "benc: decode depth must be positive" }
    }

    internal fun enter() {
        if (depth >= maxDepth) throw BstdDecodeLimitException()
        depth++
    }

    internal fun leave() {
        if (depth > 0) depth--
    }
}

typealias DepthSkipFunc = (b: ByteArray, n: Int, d: DecodeDepth) -> Int
typealias DepthUnmarshalFunc<T> = (b: ByteArray, n: Int, d: DecodeDepth) -> Pair<Int, T>


// --- Functional Type Aliases for Clarity ---

/** A function that calculates the marshalled size of an object of type `T`. */
typealias SizeFunc<T> = (t: T) -> Int

/** A function that marshals an object of type `T` into a [ByteArray]. */
typealias MarshalFunc<T> = (b: ByteArray, n: Int, t: T) -> Int

/** A function that unmarshals an object of type `T` from a [ByteArray]. */
typealias UnmarshalFunc<T> = (b: ByteArray, n: Int) -> Pair<Int, T>

/** A function that skips over a marshalled object in a [ByteArray]. */
typealias SkipFunc = (b: ByteArray, n: Int) -> Int


/**
 * Provides functions for binary serialization (marshalling) and deserialization (unmarshalling).
 * This is a complete Kotlin port of the Go `benc` package, designed for performance and ease of use.
 */
object Bstd {
    private const val MAX_VARINT_LEN_64 = 10 // Max bytes for a 64-bit varint
    private val TERMINATOR_BYTES = byteArrayOf(1, 1, 1, 1)
    const val MAX_DECODE_BYTES = 64 * 1024 * 1024
    const val MAX_DECODE_ELEMENTS = 1_048_576
    const val MAX_DECODE_DEPTH = 128

    // --- Private Helpers ---

    /** ZigZag encodes a [Long] to a [ULong] for efficient varint storage of signed numbers. */
    private fun Long.encodeZigZag(): ULong = ((this shl 1) xor (this shr 63)).toULong()

    /** Decodes a ZigZag-encoded [ULong] back to a [Long]. */
    private fun ULong.decodeZigZag(): Long = ((this shr 1).toLong()) xor (-(this and 1u).toLong())

    /** Checks if the buffer `b` has at least `needed` bytes remaining from offset `n`. */
    @JvmStatic
    @Suppress("NOTHING_TO_INLINE")
    private inline fun checkBounds(b: ByteArray, n: Int, needed: Int) {
        if (n < 0 || n > b.size || needed < 0 || b.size - n < needed) {
            throw BstdBufferTooSmallException()
        }
    }

    private fun checkedLength(b: ByteArray, n: Int, length: ULong): Int {
        if (length > MAX_DECODE_BYTES.toULong()) throw BstdOverflowException()
        val size = length.toInt()
        checkBounds(b, n, size)
        return size
    }

    private fun checkedCount(b: ByteArray, n: Int, count: ULong, minimum: Int = 1): Int {
        if (count > MAX_DECODE_ELEMENTS.toULong()) throw BstdOverflowException()
        checkBounds(b, n, TERMINATOR_BYTES.size)
        if (count > ((b.size - n - TERMINATOR_BYTES.size) / minimum).toULong()) throw BstdBufferTooSmallException()
        return count.toInt()
    }

    private fun requireProgress(before: Int, after: Int, b: ByteArray) {
        if (after <= before || after > b.size) throw BstdException("check for a mistake in the unmarshal process")
    }

    private fun checkTerminator(b: ByteArray, n: Int): Int {
        checkBounds(b, n, TERMINATOR_BYTES.size)
        if (!b.copyOfRange(n, n + TERMINATOR_BYTES.size).contentEquals(TERMINATOR_BYTES))
            throw BstdInvalidTerminatorException()
        return n + TERMINATOR_BYTES.size
    }

    private fun decodeUtf8(b: ByteArray, n: Int, length: Int): String {
        try {
            return StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(b, n, length)).toString()
        } catch (ex: java.nio.charset.CharacterCodingException) {
            throw BstdException("invalid UTF-8")
        }
    }

    private fun encodeUtf8(value: String): ByteArray {
        try {
            val bytes = StandardCharsets.UTF_8.newEncoder()
                .onMalformedInput(CodingErrorAction.REPORT)
                .onUnmappableCharacter(CodingErrorAction.REPORT)
                .encode(CharBuffer.wrap(value))
            val result = ByteArray(bytes.remaining())
            bytes.get(result)
            return result
        } catch (ex: java.nio.charset.CharacterCodingException) {
            throw BstdException("invalid UTF-16 string")
        }
    }

    /** Creates a little-endian ByteBuffer for a specific portion of the main buffer. */
    @JvmStatic
    private fun bufferFor(b: ByteArray, n: Int, size: Int): ByteBuffer {
        checkBounds(b, n, size)
        return ByteBuffer.wrap(b, n, size).order(ByteOrder.LITTLE_ENDIAN)
    }

    // --- String ---

    /** Returns the number of bytes needed to marshal a string. */
    @JvmStatic
    fun sizeString(str: String): Int {
        val byteLength = encodeUtf8(str).size
        return byteLength + sizeULongAsVarint(byteLength.toULong())
    }

    /** Marshals a string into `b` at offset `n`. */
    @JvmStatic
    fun marshalString(b: ByteArray, n: Int, str: String): Int {
        val strBytes = encodeUtf8(str)
        checkBounds(b, n, strBytes.size)
        checkBounds(b, n, strBytes.size + sizeULongAsVarint(strBytes.size.toULong()))
        val newN = marshalULongAsVarint(b, n, strBytes.size.toULong())
        checkBounds(b, newN, strBytes.size)
        strBytes.copyInto(b, newN)
        return newN + strBytes.size
    }

    /** Unmarshals a string from `b` at offset `n`. Returns the new offset and the string. */
    @JvmStatic
    fun unmarshalString(b: ByteArray, n: Int): Pair<Int, String> {
        val (newN, len) = unmarshalULongAsVarint(b, n)
        val strLen = checkedLength(b, newN, len)
        val str = decodeUtf8(b, newN, strLen)
        return (newN + strLen) to str
    }

    /** Skips a marshalled string in `b` starting at offset `n`. */
    @JvmStatic
    fun skipString(b: ByteArray, n: Int): Int {
        val (newN, len) = unmarshalULongAsVarint(b, n)
        val strLen = checkedLength(b, newN, len)
        decodeUtf8(b, newN, strLen)
        return newN + strLen
    }

    // --- List (Slice) ---

    /** Skips a marshalled list in `b`. Requires a function to skip each element. */
    @JvmStatic
    fun skipSlice(b: ByteArray, n: Int, skipElement: SkipFunc): Int {
        val (countN, elementCount) = unmarshalULongAsVarint(b, n)
        val count = checkedCount(b, countN, elementCount)
        var currentN = countN
        for (i in 0 until count) {
            val before = currentN
            currentN = skipElement(b, currentN)
            requireProgress(before, currentN, b)
        }
        return checkTerminator(b, currentN)
    }

    /** Returns the bytes needed to marshal a list with dynamically-sized elements. */
    @JvmStatic
    fun <T> sizeSlice(slice: List<T>, sizer: SizeFunc<T>): Int {
        val len = slice.size.toULong()
        return TERMINATOR_BYTES.size + sizeULongAsVarint(len) + slice.sumOf(sizer)
    }

    /** Returns the bytes needed to marshal a list with fixed-size elements. */
    @JvmStatic
    fun <T> sizeFixedSlice(slice: List<T>, elementSize: Int): Int {
        val len = slice.size
        return TERMINATOR_BYTES.size + sizeULongAsVarint(len.toULong()) + (len * elementSize)
    }

    /** Marshals a list into `b`. */
    @JvmStatic
    fun <T> marshalSlice(b: ByteArray, n: Int, slice: List<T>, marshaler: MarshalFunc<T>): Int {
        var currentN = marshalULongAsVarint(b, n, slice.size.toULong())
        slice.forEach { element ->
            currentN = marshaler(b, currentN, element)
        }
        checkBounds(b, currentN, TERMINATOR_BYTES.size)
        TERMINATOR_BYTES.copyInto(b, currentN)
        return currentN + TERMINATOR_BYTES.size
    }

    /**
     * Unmarshals a list from `b`.
     */
    @JvmStatic
    fun <T> unmarshalSlice(b: ByteArray, n: Int, unmarshaler: UnmarshalFunc<T>): Pair<Int, List<T>> {
        val (countN, elementCount) = unmarshalULongAsVarint(b, n)
        val s = checkedCount(b, countN, elementCount)
        var currentN = countN
        val resultList = ArrayList<T>(s)
        for (i in 0 until s) {
            val before = currentN
            val (nextN, element) = unmarshaler(b, currentN)
            requireProgress(before, nextN, b)
            resultList.add(element)
            currentN = nextN
        }
        return checkTerminator(b, currentN) to resultList
    }

    // --- Map ---

    /** Skips a marshalled map in `b`. Requires functions to skip keys and values. */
    @JvmStatic
    fun skipMap(b: ByteArray, n: Int, skipKey: SkipFunc, skipValue: SkipFunc): Int {
        val (countN, pairCount) = unmarshalULongAsVarint(b, n)
        val count = checkedCount(b, countN, pairCount, 2)
        var currentN = countN
        for (i in 0 until count) {
            val beforeKey = currentN
            currentN = skipKey(b, currentN)
            requireProgress(beforeKey, currentN, b)
            val beforeVal = currentN
            currentN = skipValue(b, currentN)
            requireProgress(beforeVal, currentN, b)
        }
        return checkTerminator(b, currentN)
    }

    /** Returns the bytes needed to marshal a map. */
    @JvmStatic
    fun <K, V> sizeMap(map: Map<K, V>, keySizer: SizeFunc<K>, valueSizer: SizeFunc<V>): Int {
        var totalSize = TERMINATOR_BYTES.size + sizeULongAsVarint(map.size.toULong())
        for ((key, value) in map) {
            totalSize += keySizer(key)
            totalSize += valueSizer(value)
        }
        return totalSize
    }

    /** Marshals a map into `b`. */
    @JvmStatic
    fun <K, V> marshalMap(b: ByteArray, n: Int, map: Map<K, V>, keyMarshaler: MarshalFunc<K>, valueMarshaler: MarshalFunc<V>): Int {
        var currentN = marshalULongAsVarint(b, n, map.size.toULong())
        for ((key, value) in map) {
            currentN = keyMarshaler(b, currentN, key)
            currentN = valueMarshaler(b, currentN, value)
        }
        checkBounds(b, currentN, TERMINATOR_BYTES.size)
        TERMINATOR_BYTES.copyInto(b, currentN)
        return currentN + TERMINATOR_BYTES.size
    }

    /**
     * Unmarshals a map from `b`.
     *
     * **Note**: This function returns a [LinkedHashMap] to provide predictable iteration order,
     * a feature not guaranteed by standard Maps or by the original Go implementation.
     *
     */
    @JvmStatic
    fun <K, V> unmarshalMap(b: ByteArray, n: Int, keyUnmarshaler: UnmarshalFunc<K>, valueUnmarshaler: UnmarshalFunc<V>): Pair<Int, Map<K, V>> {
        val (countN, pairCount) = unmarshalULongAsVarint(b, n)
        val s = checkedCount(b, countN, pairCount, 2)
        var currentN = countN
        val resultMap = LinkedHashMap<K, V>(s)
        for (i in 0 until s) {
            val (keyN, key) = keyUnmarshaler(b, currentN)
            requireProgress(currentN, keyN, b)
            val (valueN, value) = valueUnmarshaler(b, keyN)
            requireProgress(keyN, valueN, b)
            if (resultMap.containsKey(key)) throw BstdException("duplicate map key")
            resultMap[key] = value
            currentN = valueN
        }
        return checkTerminator(b, currentN) to resultMap
    }

    // --- Byte & ByteArray ---

    /** Skips a single byte. */
    @JvmStatic
    fun skipByte(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 1); return n + 1 }

    /** Returns the size of a marshalled byte (always 1). */
    @JvmStatic
    fun sizeByte(): Int = 1

    /** Marshals a single byte. */
    @JvmStatic
    fun marshalByte(b: ByteArray, n: Int, value: Byte): Int {
        checkBounds(b, n, 1)
        b[n] = value
        return n + 1
    }

    /** Unmarshals a single byte. */
    @JvmStatic
    fun unmarshalByte(b: ByteArray, n: Int): Pair<Int, Byte> {
        checkBounds(b, n, 1)
        return (n + 1) to b[n]
    }

    /** Skips a marshalled byte array. */
    @JvmStatic
    fun skipBytes(b: ByteArray, n: Int): Int {
        val (offset, len) = unmarshalULongAsVarint(b, n)
        return offset + checkedLength(b, offset, len)
    }

    /** Returns the bytes needed to marshal a byte array. */
    @JvmStatic
    fun sizeBytes(bs: ByteArray): Int = bs.size + sizeULongAsVarint(bs.size.toULong())

    /** Marshals a byte array into `b`. */
    @JvmStatic
    fun marshalBytes(b: ByteArray, n: Int, bs: ByteArray): Int {
        checkBounds(b, n, bs.size)
        checkBounds(b, n, bs.size + sizeULongAsVarint(bs.size.toULong()))
        val newN = marshalULongAsVarint(b, n, bs.size.toULong())
        checkBounds(b, newN, bs.size)
        bs.copyInto(b, newN)
        return newN + bs.size
    }

    /**
     * Unmarshals a byte array from `b`.
     * This method always returns a new, copied byte array to ensure data integrity.
     */
    @JvmStatic
    fun unmarshalBytes(b: ByteArray, n: Int): Pair<Int, ByteArray> {
        val (newN, len) = unmarshalULongAsVarint(b, n)
        val bytesLen = checkedLength(b, newN, len)
        return (newN + bytesLen) to b.copyOfRange(newN, newN + bytesLen)
    }

    // --- Varint Signed (Long) ---

    /** Skips a varint in `b`. */
    @JvmStatic
    fun skipVarint(b: ByteArray, n: Int): Int {
        for (i in 0 until MAX_VARINT_LEN_64) {
            val index = n + i
            checkBounds(b, index, 1)
            if (b[index] >= 0) { // Check if MSB is 0
                if (i == MAX_VARINT_LEN_64 - 1 && b[index] > 1) throw BstdOverflowException()
                return n + i + 1
            }
        }
        throw BstdOverflowException()
    }

    /** Returns the bytes needed to marshal a [Long] as a ZigZag-encoded varint. */
    @JvmStatic
    fun sizeLongAsVarint(v: Long): Int = sizeULongAsVarint(v.encodeZigZag())

    /** Marshals a [Long] as a ZigZag-encoded varint. */
    @JvmStatic
    fun marshalLongAsVarint(b: ByteArray, n: Int, v: Long): Int = marshalULongAsVarint(b, n, v.encodeZigZag())

    /** Unmarshals a ZigZag-encoded varint into a [Long]. */
    @JvmStatic
    fun unmarshalLongAsVarint(b: ByteArray, n: Int): Pair<Int, Long> {
        val (newN, ulongVal) = unmarshalULongAsVarint(b, n)
        return newN to ulongVal.decodeZigZag()
    }

    // --- Varint Unsigned (ULong) ---

    /**
     * Returns the bytes needed to marshal a [ULong] as a varint.
     *
     * **Note**: [ULong] is used here to maintain direct binary compatibility with Go's `uint` type,
     * which is 64-bit on target platforms and does not use ZigZag encoding.
     */
    @JvmStatic
    fun sizeULongAsVarint(v: ULong): Int {
        return when {
            v < 1uL shl 7 -> 1
            v < 1uL shl 14 -> 2
            v < 1uL shl 21 -> 3
            v < 1uL shl 28 -> 4
            v < 1uL shl 35 -> 5
            v < 1uL shl 42 -> 6
            v < 1uL shl 49 -> 7
            v < 1uL shl 56 -> 8
            v < 1uL shl 63 -> 9
            else -> 10
        }
    }

    /** Marshals a [ULong] as a varint. */
    @JvmStatic
    fun marshalULongAsVarint(b: ByteArray, n: Int, v: ULong): Int {
        checkBounds(b, n, sizeULongAsVarint(v))
        var value = v
        var i = n
        while (value >= 0x80u) {
            checkBounds(b, i, 1)
            b[i] = (value.toByte().toInt() or 0x80).toByte()
            value = value shr 7
            i++
        }
        checkBounds(b, i, 1)
        b[i] = value.toByte()
        return i + 1
    }

    /** Unmarshals a varint into a [ULong]. */
    @JvmStatic
    fun unmarshalULongAsVarint(b: ByteArray, n: Int): Pair<Int, ULong> {
        var result = 0uL
        var shift = 0
        for (i in 0 until MAX_VARINT_LEN_64) {
            val index = n + i
            checkBounds(b, index, 1)
            val byte = b[index]
            result = result or ((byte.toLong() and 0x7F).toULong() shl shift)
            if (byte >= 0) { // MSB is 0, this is the last byte
                if (i == MAX_VARINT_LEN_64 - 1 && byte > 1) throw BstdOverflowException()
                return (n + i + 1) to result
            }
            shift += 7
        }
        throw BstdOverflowException()
    }

    // --- Fixed-size Primitives ---

    // Int64 / Long
    @JvmStatic fun skipInt64(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 8); return n + 8 }
    @JvmStatic fun sizeInt64(): Int = 8
    @JvmStatic fun marshalInt64(b: ByteArray, n: Int, v: Long): Int { bufferFor(b, n, 8).putLong(v); return n + 8 }
    @JvmStatic fun unmarshalInt64(b: ByteArray, n: Int): Pair<Int, Long> = (n + 8) to bufferFor(b, n, 8).long

    // UInt64 / ULong
    @JvmStatic fun skipUInt64(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 8); return n + 8 }
    @JvmStatic fun sizeUInt64(): Int = 8
    @JvmStatic fun marshalUInt64(b: ByteArray, n: Int, v: ULong): Int { bufferFor(b, n, 8).putLong(v.toLong()); return n + 8 }
    @JvmStatic fun unmarshalUInt64(b: ByteArray, n: Int): Pair<Int, ULong> = (n + 8) to bufferFor(b, n, 8).long.toULong()

    // Int32 / Int
    @JvmStatic fun skipInt32(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 4); return n + 4 }
    @JvmStatic fun sizeInt32(): Int = 4
    @JvmStatic fun marshalInt32(b: ByteArray, n: Int, v: Int): Int { bufferFor(b, n, 4).putInt(v); return n + 4 }
    @JvmStatic fun unmarshalInt32(b: ByteArray, n: Int): Pair<Int, Int> = (n + 4) to bufferFor(b, n, 4).int

    // UInt32 / UInt
    @JvmStatic fun skipUInt32(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 4); return n + 4 }
    @JvmStatic fun sizeUInt32(): Int = 4
    @JvmStatic fun marshalUInt32(b: ByteArray, n: Int, v: UInt): Int { bufferFor(b, n, 4).putInt(v.toInt()); return n + 4 }
    @JvmStatic fun unmarshalUInt32(b: ByteArray, n: Int): Pair<Int, UInt> = (n + 4) to bufferFor(b, n, 4).int.toUInt()

    // Int16 / Short
    @JvmStatic fun skipInt16(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 2); return n + 2 }
    @JvmStatic fun sizeInt16(): Int = 2
    @JvmStatic fun marshalInt16(b: ByteArray, n: Int, v: Short): Int { bufferFor(b, n, 2).putShort(v); return n + 2 }
    @JvmStatic fun unmarshalInt16(b: ByteArray, n: Int): Pair<Int, Short> = (n + 2) to bufferFor(b, n, 2).short

    // UInt16 / UShort
    @JvmStatic fun skipUInt16(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 2); return n + 2 }
    @JvmStatic fun sizeUInt16(): Int = 2
    @JvmStatic fun marshalUInt16(b: ByteArray, n: Int, v: UShort): Int { bufferFor(b, n, 2).putShort(v.toShort()); return n + 2 }
    @JvmStatic fun unmarshalUInt16(b: ByteArray, n: Int): Pair<Int, UShort> = (n + 2) to bufferFor(b, n, 2).short.toUShort()

    // Int8 / Byte
    @JvmStatic fun skipInt8(b: ByteArray, n: Int): Int = skipByte(b, n)
    @JvmStatic fun sizeInt8(): Int = sizeByte()
    @JvmStatic fun marshalInt8(b: ByteArray, n: Int, v: Byte): Int = marshalByte(b, n, v)
    @JvmStatic fun unmarshalInt8(b: ByteArray, n: Int): Pair<Int, Byte> = unmarshalByte(b, n)

    // Float64 / Double
    @JvmStatic fun skipFloat64(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 8); return n + 8 }
    @JvmStatic fun sizeFloat64(): Int = 8
    @JvmStatic fun marshalFloat64(b: ByteArray, n: Int, v: Double): Int { bufferFor(b, n, 8).putDouble(v); return n + 8 }
    @JvmStatic fun unmarshalFloat64(b: ByteArray, n: Int): Pair<Int, Double> = (n + 8) to bufferFor(b, n, 8).double

    // Float32 / Float
    @JvmStatic fun skipFloat32(_b: ByteArray, n: Int): Int { checkBounds(_b, n, 4); return n + 4 }
    @JvmStatic fun sizeFloat32(): Int = 4
    @JvmStatic fun marshalFloat32(b: ByteArray, n: Int, v: Float): Int { bufferFor(b, n, 4).putFloat(v); return n + 4 }
    @JvmStatic fun unmarshalFloat32(b: ByteArray, n: Int): Pair<Int, Float> = (n + 4) to bufferFor(b, n, 4).float

    // --- Boolean ---

    /** Skips a boolean value (1 byte). */
    @JvmStatic
    fun skipBoolean(_b: ByteArray, n: Int): Int = unmarshalBoolean(_b, n).first

    /** Returns the size of a marshalled boolean (always 1). */
    @JvmStatic
    fun sizeBoolean(): Int = 1

    /** Marshals a boolean value. */
    @JvmStatic
    fun marshalBoolean(b: ByteArray, n: Int, v: Boolean): Int {
        checkBounds(b, n, 1)
        b[n] = if (v) 1 else 0
        return n + 1
    }

    /** Unmarshals a boolean value. */
    @JvmStatic
    fun unmarshalBoolean(b: ByteArray, n: Int): Pair<Int, Boolean> {
        checkBounds(b, n, 1)
        if (b[n] != 0.toByte() && b[n] != 1.toByte()) throw BstdException("invalid boolean")
        return (n + 1) to (b[n].toInt() == 1)
    }

    // --- Time (Instant) ---
    // Go version uses UnixNano as int64. We use java.time.Instant.

    /** Skips a marshalled time value (8 bytes). */
    @JvmStatic
    fun skipTime(b: ByteArray, n: Int): Int = skipInt64(b, n)

    /** Returns the size of a marshalled time value (always 8). */
    @JvmStatic
    fun sizeTime(): Int = 8

    /** Marshals an [Instant] as its nanosecond epoch value. */
    @JvmStatic
    fun marshalTime(b: ByteArray, n: Int, t: Instant): Int {
        val nano = try {
            Math.addExact(Math.multiplyExact(t.epochSecond, 1_000_000_000L), t.nano.toLong())
        } catch (ex: ArithmeticException) { throw BstdOverflowException("time exceeds signed 64-bit nanoseconds") }
        return marshalInt64(b, n, nano)
    }

    /** Unmarshals an [Instant] from its nanosecond epoch value. */
    @JvmStatic
    fun unmarshalTime(b: ByteArray, n: Int): Pair<Int, Instant> {
        val (newN, nano) = unmarshalInt64(b, n)
        val sec = nano / 1_000_000_000
        val nanoOfSec = (nano % 1_000_000_000).toInt()
        return newN to Instant.ofEpochSecond(sec, nanoOfSec.toLong())
    }

    // --- Pointer (Nullable) ---
    // In Kotlin, Go pointers are represented as nullable types (`T?`).

    /** Skips a marshalled nullable field. */
    @JvmStatic
    fun skipPointer(b: ByteArray, n: Int, skipElement: SkipFunc): Int {
        val (newN, hasValue) = unmarshalBoolean(b, n)
        if (!hasValue) return newN
        val after = skipElement(b, newN)
        requireProgress(newN, after, b)
        return after
    }

    /** Returns the bytes needed to marshal a nullable value. */
    @JvmStatic
    fun <T : Any> sizePointer(v: T?, sizeFn: SizeFunc<T>): Int =
        sizeBoolean() + (if (v != null) sizeFn(v) else 0)


    /** Marshals a nullable value, prefixed with a boolean flag. */
    @JvmStatic
    fun <T : Any> marshalPointer(b: ByteArray, n: Int, v: T?, marshalFn: MarshalFunc<T>): Int {
        val newN = marshalBoolean(b, n, v != null)
        return if (v != null) marshalFn(b, newN, v) else newN
    }

    /** Unmarshals a nullable value. Returns null if the value was marshalled as nil. */
    @JvmStatic
    fun <T : Any> unmarshalPointer(b: ByteArray, n: Int, unmarshaler: UnmarshalFunc<T>): Pair<Int, T?> {
        val (newN, hasValue) = unmarshalBoolean(b, n)
        if (!hasValue) return newN to null
        val (after, value) = unmarshaler(b, newN)
        requireProgress(newN, after, b)
        return after to value
    }

    // --- Varint Skip Aliases ---

    @JvmStatic fun skipUint(b: ByteArray, n: Int): Int = skipVarint(b, n)
    @JvmStatic fun skipInt(b: ByteArray, n: Int): Int = skipVarint(b, n)

    // --- Fixed-size Array ([N]T) & Byte Array ([N]byte) ---

    @JvmStatic
    fun <T> sizeArray(arr: List<T>, sizer: SizeFunc<T>): Int = arr.sumOf(sizer)

    @JvmStatic
    fun <T> marshalArray(b: ByteArray, n: Int, arr: List<T>, marshaler: MarshalFunc<T>): Int {
        var currentN = n
        arr.forEach { element -> currentN = marshaler(b, currentN, element) }
        return currentN
    }

    @JvmStatic
    fun <T> unmarshalArray(b: ByteArray, n: Int, count: Int, unmarshaler: UnmarshalFunc<T>): Pair<Int, List<T>> {
        if (count < 0 || count > MAX_DECODE_ELEMENTS) throw BstdOverflowException()
        checkBounds(b, n, 0)
        if (count > b.size - n) throw BstdBufferTooSmallException()
        var currentN = n
        val resultList = ArrayList<T>(count)
        for (i in 0 until count) {
            val before = currentN
            val (nextN, element) = unmarshaler(b, currentN)
            requireProgress(before, nextN, b)
            resultList.add(element)
            currentN = nextN
        }
        return currentN to resultList
    }

    @JvmStatic
    fun skipArray(b: ByteArray, n: Int, count: Int, skipElement: SkipFunc): Int {
        if (count < 0 || count > MAX_DECODE_ELEMENTS) throw BstdOverflowException()
        checkBounds(b, n, 0)
        if (count > b.size - n) throw BstdBufferTooSmallException()
        var currentN = n
        for (i in 0 until count) {
            val before = currentN
            currentN = skipElement(b, currentN)
            requireProgress(before, currentN, b)
        }
        return currentN
    }

    @JvmStatic fun sizeByteArray(len: Int): Int = len

    @JvmStatic
    fun marshalByteArray(b: ByteArray, n: Int, src: ByteArray): Int {
        checkBounds(b, n, src.size)
        src.copyInto(b, n)
        return n + src.size
    }

    @JvmStatic
    fun unmarshalByteArray(b: ByteArray, n: Int, len: Int): Pair<Int, ByteArray> {
        if (len < 0 || len > MAX_DECODE_BYTES) throw BstdOverflowException()
        checkBounds(b, n, len)
        return (n + len) to b.copyOfRange(n, n + len)
    }

    @JvmStatic
    fun skipByteArray(b: ByteArray, n: Int, len: Int): Int {
        if (len < 0 || len > MAX_DECODE_BYTES) throw BstdOverflowException()
        checkBounds(b, n, len)
        return n + len
    }

    // --- Depth-Aware Composite Decoders ---

    private inline fun <R> withDepth(depth: DecodeDepth, block: () -> R): R {
        depth.enter()
        return try {
            block()
        } finally {
            depth.leave()
        }
    }

    @JvmStatic
    fun skipSliceWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, skipElement: DepthSkipFunc): Int =
        withDepth(depth) { skipSlice(b, n) { buf, off -> skipElement(buf, off, depth) } }

    @JvmStatic
    fun <T> unmarshalSliceWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, unmarshaler: DepthUnmarshalFunc<T>): Pair<Int, List<T>> =
        withDepth(depth) { unmarshalSlice(b, n) { buf, off -> unmarshaler(buf, off, depth) } }

    @JvmStatic
    fun skipMapWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, skipKey: DepthSkipFunc, skipValue: DepthSkipFunc): Int =
        withDepth(depth) {
            skipMap(b, n,
                { buf, off -> skipKey(buf, off, depth) },
                { buf, off -> skipValue(buf, off, depth) })
        }

    @JvmStatic
    fun <K, V> unmarshalMapWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, keyUnmarshaler: DepthUnmarshalFunc<K>, valueUnmarshaler: DepthUnmarshalFunc<V>): Pair<Int, Map<K, V>> =
        withDepth(depth) {
            unmarshalMap(b, n,
                { buf, off -> keyUnmarshaler(buf, off, depth) },
                { buf, off -> valueUnmarshaler(buf, off, depth) })
        }

    @JvmStatic
    fun skipPointerWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, skipElement: DepthSkipFunc): Int =
        withDepth(depth) { skipPointer(b, n) { buf, off -> skipElement(buf, off, depth) } }

    @JvmStatic
    fun <T : Any> unmarshalPointerWithDepth(b: ByteArray, n: Int, depth: DecodeDepth, unmarshaler: DepthUnmarshalFunc<T>): Pair<Int, T?> =
        withDepth(depth) { unmarshalPointer(b, n) { buf, off -> unmarshaler(buf, off, depth) } }

    @JvmStatic
    fun skipArrayWithDepth(b: ByteArray, n: Int, count: Int, depth: DecodeDepth, skipElement: DepthSkipFunc): Int =
        withDepth(depth) { skipArray(b, n, count) { buf, off -> skipElement(buf, off, depth) } }

    @JvmStatic
    fun <T> unmarshalArrayWithDepth(b: ByteArray, n: Int, count: Int, depth: DecodeDepth, unmarshaler: DepthUnmarshalFunc<T>): Pair<Int, List<T>> =
        withDepth(depth) { unmarshalArray(b, n, count) { buf, off -> unmarshaler(buf, off, depth) } }
}
