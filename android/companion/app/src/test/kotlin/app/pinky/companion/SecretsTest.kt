package app.pinky.companion

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SecretsTest {

    @Test
    fun aKoreanVerificationTextHidesItsCode() {
        val body = "[Web발신] KB국민카드 인증번호 482913 입니다. 3분 안에 입력해 주세요."
        assertTrue(Secrets.isVerification(body))
        assertTrue(Secrets.hasCodes(body))
        val masked = Secrets.maskCodes(body)
        assertFalse(masked.contains("482913"))
        assertTrue(masked.contains("●●●●●●"))
        // The rest of the message stays, so an agent can still tell who sent it and why.
        assertTrue(masked.contains("KB국민카드"))
    }

    @Test
    fun anEnglishVerificationTextHidesItsCode() {
        val body = "Your verification code is 9281. Do not share it."
        val masked = Secrets.maskCodes(body)
        assertFalse(masked.contains("9281"))
        assertTrue(masked.contains("●●●●"))
    }

    @Test
    fun anOrdinaryMessageKeepsItsNumbers() {
        val body = "내일 12시 30분에 402호에서 만나요. 12,300원입니다."
        assertFalse(Secrets.isVerification(body))
        assertEquals(body, Secrets.maskCodes(body))
        assertFalse(Secrets.hasCodes(body))
    }

    @Test
    fun amountsAndDatesInAVerificationTextAreNotCodes() {
        // A bank's alert that also says 인증: the amount and the date stay readable.
        val body = "인증 안내: 2026-12-10 12,300원 결제되었습니다. 문의 1588-9999"
        val masked = Secrets.maskCodes(body)
        assertTrue(masked.contains("2026-12-10"))
        assertTrue(masked.contains("12,300원"))
    }

    @Test
    fun theTitleAndTextTogetherDecide() {
        val title = "인증번호"
        val text = "482913"
        assertEquals("●●●●●●", Secrets.maskCodes(text, title + "\n" + text))
        // Neither alone says it is a verification, so nothing is hidden.
        assertEquals(text, Secrets.maskCodes(text))
    }
}
