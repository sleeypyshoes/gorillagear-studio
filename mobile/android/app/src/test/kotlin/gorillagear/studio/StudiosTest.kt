package gorillagear.studio

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class StudiosTest {
    @Test fun `any of the apps' addresses leads to Studio`() {
        assertEquals("http://192.168.0.10:8070", Studios.parse("192.168.0.10")?.base)
        assertEquals("http://192.168.0.10:8070", Studios.parse("http://192.168.0.10:8000/remote")?.base)
        assertEquals("http://pi.local:8071", Studios.parse("pi.local:8071")?.base)
    }

    @Test fun `plain http to the internet is refused`() {
        assertNull(Studios.parse("http://example.com"))
        assertNull(Studios.parse("not an address"))
    }

    @Test fun `only Studio's own answer counts`() {
        assertEquals("studio-pi", Studios.nameIn("""{"app":"gorillagear-studio","machine":"studio-pi"}"""))
        assertNull(Studios.nameIn("""{"app":"multicam","machine":"studio-pi"}"""))
        assertNull(Studios.nameIn("<html>"))
    }
}
