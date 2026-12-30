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

    @Test fun `a page of another machine leads to its front door, as it was given`() {
        assertEquals("http://192.168.0.10:8070", Studios.door("http://192.168.0.10:8070/?grant=abc#x")?.base)
        assertEquals("http://100.101.1.2:8070", Studios.door("http://100.101.1.2:8070/")?.base)
        assertEquals("http://192.168.0.10", Studios.door("http://192.168.0.10/")?.base)
        for (no in listOf("https://gorillagear.uk/studio", "http://127.0.0.1:8070/", "http://localhost:8070/", "http://127.1.1.1/", "http://[::1]:8070/", "mailto:a@b.uk")) assertNull(no, Studios.door(no))
    }

    @Test fun `an app's page on another machine belongs to the Studio beside it`() {
        fun doors(page: String) = Studios.doors(page).map { it.base }
        assertEquals(listOf("http://10.43.0.1:8080", "http://10.43.0.1:8070"), doors("http://10.43.0.1:8080/?x=1"))
        assertEquals(listOf("http://10.43.0.1:8070"), doors("http://10.43.0.1:8070/"))
        assertEquals(emptyList<String>(), doors("http://127.0.0.1:8080/"))
        assertEquals(emptyList<String>(), doors("https://gorillagear.uk/studio"))
    }

    @Test fun `a machine is remembered once, by its newest address`() {
        fun at(host: String, name: String) = Found(name, Studios.parse(host)!!)
        var kept: String? = null
        for (one in listOf(at("192.168.0.10", "pi"), at("192.168.0.11", "laptop"), at("192.168.0.12", "pi"))) kept = Studios.remember(kept, one)
        assertEquals(listOf("pi" to "192.168.0.12:8070", "laptop" to "192.168.0.11:8070"), Studios.joined(kept).map { it.name to it.address.short })
        for (i in 20..40) kept = Studios.remember(kept, at("192.168.0.$i", "n$i"))
        assertEquals(6, Studios.joined(kept).size)
        assertEquals(emptyList<Found>(), Studios.joined("nonsense"))
    }

    @Test fun `only Studio's own answer counts`() {
        assertEquals("studio-pi", Studios.nameIn("""{"app":"gorillagear-studio","machine":"studio-pi"}"""))
        assertNull(Studios.nameIn("""{"app":"multicam","machine":"studio-pi"}"""))
        assertNull(Studios.nameIn("<html>"))
    }
}
