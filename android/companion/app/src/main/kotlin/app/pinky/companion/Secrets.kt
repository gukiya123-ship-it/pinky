package app.pinky.companion

/**
 * One-time codes and other secrets in the text of a message or a
 * notification: [maskCodes] hides them on the phone, before the text is
 * given to a client, so an agent reading a verification SMS for its sender
 * and wording never gets the code itself. The decision is the message's
 * ([context] may be its title with its text), and a text that is not a
 * verification text comes back unchanged.
 */
object Secrets {
    // The words that make a text a verification text: Korean, English and
    // the Chinese and Japanese forms Android's own apps use.
    private val CODE_CONTEXT = Regex(
        "인증\\s*번호|인증\\s*코드|확인\\s*번호|본인\\s*확인|보안\\s*코드|일회용\\s*번호|" +
            "OTP|one[ -]?time|verification|passcode|security code|" +
            "验证码|驗證碼|認証コード|確認コード",
        RegexOption.IGNORE_CASE,
    )

    // A run of 4 to 8 digits that is not part of a longer number, a thousand
    // separator, a decimal, a range or an amount: 12,345원, 2026-12-10,
    // 1588-9999 and 12.5 stay as they are, while a code at the end of a
    // sentence ("9281.") is still a code.
    private val CODE = Regex("""(?<![\d,.\-])\d{4,8}(?![\d,\-원]|\.\d)""")

    /** True for a one-time code text (인증번호, OTP, verification code...). */
    fun isVerification(text: String): Boolean = CODE_CONTEXT.containsMatchIn(text)

    /**
     * Every one-time code in [text] becomes as many "●" as it had digits,
     * when [context] (by default [text]) reads as a verification text; other
     * texts come back unchanged.
     */
    fun maskCodes(text: String, context: String = text): String {
        if (!isVerification(context)) return text
        return CODE.replace(text) { m -> "●".repeat(m.value.length) }
    }

    /** Whether [text] held a code that [maskCodes] hid, for the reply's otp_masked. */
    fun hasCodes(text: String, context: String = text): Boolean =
        isVerification(context) && CODE.containsMatchIn(text)
}
