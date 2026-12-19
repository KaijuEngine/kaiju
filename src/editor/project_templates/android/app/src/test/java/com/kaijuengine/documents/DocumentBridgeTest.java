package com.kaijuengine.documents;

import org.junit.Test;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.util.Random;

import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertThrows;
import static org.junit.Assert.assertTrue;

public class DocumentBridgeTest {
    private static class Source extends ByteArrayInputStream {
        boolean closed;

        Source(byte[] bytes) {
            super(bytes);
        }

        @Override
        public void close() {
            closed = true;
        }
    }

    @Test
    public void copiesBinaryAcrossBuffersAtLimit() throws IOException {
        byte[] data = new byte[65537];
        new Random(42).nextBytes(data);
        Source in = new Source(data);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        DocumentBridge.copy(in, () -> out, data.length);
        assertTrue(in.closed);
        assertArrayEquals(data, out.toByteArray());
    }

    @Test
    public void enforcesLimitEvenIfLengthIsUnknown() {
        Source in = new Source(new byte[65537]);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        assertThrows(IOException.class, () -> DocumentBridge.copy(in, () -> out, 65536));
        assertTrue(in.closed);
        assertTrue(out.size() <= 65536);
    }

    @Test
    public void handlesUnavailableProvider() {
        Source in = new Source(new byte[1]);
        assertThrows(IOException.class, () -> DocumentBridge.copy(null, ByteArrayOutputStream::new, 1));
        assertThrows(IOException.class, () -> DocumentBridge.copy(in, () -> null, 1));
        assertTrue(in.closed);
    }

    @Test
    public void closesInputWhenDestinationOpenFails() {
        Source in = new Source(new byte[1]);
        assertThrows(IOException.class, () -> DocumentBridge.copy(in, () -> {
            throw new IOException("Provider denied access");
        }, 1));
        assertTrue(in.closed);
    }

    @Test
    public void propagatesProviderWriteFailure() {
        Source in = new Source(new byte[1]);
        assertThrows(IOException.class, () -> DocumentBridge.copy(in, () -> new OutputStream() {
            @Override
            public void write(int value) throws IOException {
                throw new IOException("Out of space");
            }
        }, 1));
        assertTrue(in.closed);
    }

    @Test
    public void propagatesProviderCloseFailure() {
        Source in = new Source(new byte[1]);
        assertThrows(IOException.class, () -> DocumentBridge.copy(in, () -> new ByteArrayOutputStream() {
            @Override
            public void close() throws IOException {
                throw new IOException("Commit failed");
            }
        }, 1));
        assertTrue(in.closed);
    }
}
