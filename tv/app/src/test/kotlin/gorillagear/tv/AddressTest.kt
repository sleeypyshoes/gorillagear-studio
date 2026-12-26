package gorillagear.tv

import java.net.Inet4Address
import java.net.InetAddress
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AddressTest {
    private fun remote(typed: String) = Address.parse(typed)?.remote

    @Test fun homeAddressesGetHttpAndThePort() {
        assertEquals("http://192.168.1.20:8000/remote", remote("192.168.1.20"))
        assertEquals("http://192.168.1.20:8000/remote", remote("  http://192.168.1.20:8000/remote#set=wifi "))
        assertEquals("http://10.42.0.1:9000/remote", remote("10.42.0.1:9000"))
        assertEquals("http://autocue.local:8000/remote", remote("Autocue.local"))
        assertEquals("http://autocue:8000/remote", remote("autocue"))
        assertEquals("http://100.101.1.2:8000/remote", remote("100.101.1.2"))
    }

    @Test fun theInternetIsHttpsOnly() {
        assertEquals("https://prompter.example.com/remote", remote("prompter.example.com"))
        assertEquals("https://prompter.example.com/remote", remote("https://prompter.example.com/pin"))
        assertNull(remote("http://prompter.example.com"))
        assertNull(remote("http://8.8.8.8:8000"))
        assertNull(remote("http://172.32.0.1"))
    }

    @Test fun whatIsNoAddress() {
        for (typed in listOf("", "  ", "my prompter", "javascript:alert(1)", "ftp://192.168.1.20", "file:///sdcard/x", "192.168.1", "192.168.1.999"))
            assertNull(typed, remote(typed))
    }

    @Test fun onlyHomeAddressesAreTiedToTheWifi() {
        assertTrue(Address.parse("192.168.1.20")!!.onWifi)
        assertFalse(Address.parse("100.101.1.2")!!.onWifi)
        assertFalse(Address.parse("prompter.example.com")!!.onWifi)
    }

    @Test fun shortIsWhatAPersonWouldType() {
        assertEquals("192.168.1.20", Address.parse("192.168.1.20:8000")!!.short)
        assertEquals("192.168.1.20:9000", Address.parse("192.168.1.20:9000")!!.short)
        for (typed in listOf("192.168.1.20", "10.0.0.2:9000", "prompter.example.com"))
            assertEquals(Address.parse(typed), Address.parse(Address.parse(typed)!!.base))
    }

    @Test fun neighbours() {
        val near = Finder.neighbours(InetAddress.getByName("192.168.1.7") as Inet4Address)
        assertEquals(253, near.size)
        assertFalse("192.168.1.7" in near)
        assertTrue("192.168.1.200" in near)
    }

    @Test fun knowsThePrompterByItsTitle() {
        assertTrue(Finder.isPrompter("<!DOCTYPE html><title>PiPrompter Remote</title>"))
        assertTrue(Finder.isPrompter("<title>PiPrompter</title>"))
        assertFalse(Finder.isPrompter("<title>Router</title> PiPrompter"))
    }
}
