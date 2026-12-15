package app.missu.ui.detail

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DetailInfoCodeTest {

    @Test
    fun `matches normal code without variant suffix`() {
        assertEquals("SONE-955", searchableVideoCode("SONE-955", "sone-955"))
    }

    @Test
    fun `strips uncensored leak suffix from code and id`() {
        assertEquals(
            "SONE-955",
            searchableVideoCode("SONE-955-UNCENSORED-LEAK", "sone-955-uncensored-leak"),
        )
        assertEquals(
            "FC2-PPV-4863535",
            searchableVideoCode("FC2-PPV-4863535-UNCENSORED-LEAK", "fc2-ppv-4863535-uncensored-leak"),
        )
    }

    @Test
    fun `strips chinese and english subtitle suffixes`() {
        assertEquals(
            "SONE-955",
            searchableVideoCode("SONE-955-CHINESE-SUBTITLE", "sone-955-chinese-subtitle"),
        )
        assertEquals(
            "CESD-857",
            searchableVideoCode("CESD-857-ENGLISH-SUBTITLE", "cesd-857-english-subtitle"),
        )
    }

    @Test
    fun `matches stripped display code against suffixed video id`() {
        assertEquals(
            "SONE-955",
            searchableVideoCode("SONE-955", "sone-955-chinese-subtitle"),
        )
        assertEquals(
            "SONE-955",
            searchableVideoCode("SONE-955", "sone-955-uncensored-leak"),
        )
    }

    @Test
    fun `strips stacked variant suffixes`() {
        assertEquals(
            "SONE-955",
            baseVideoCode("SONE-955-CHINESE-SUBTITLE-UNCENSORED-LEAK"),
        )
    }

    @Test
    fun `rejects non matching values empty inputs and bare suffix`() {
        assertNull(searchableVideoCode("2025-12-19", "sone-955"))
        assertNull(searchableVideoCode("", "sone-955"))
        assertNull(searchableVideoCode("SONE-955", ""))
        assertEquals("-UNCENSORED-LEAK", baseVideoCode("-UNCENSORED-LEAK"))
    }
}
