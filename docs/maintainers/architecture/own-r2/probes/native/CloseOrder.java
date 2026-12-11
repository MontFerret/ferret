import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

class CloseOrder {
    static final List<String> events = new ArrayList<>();

    record Handle(String name) implements AutoCloseable {
        public void close() throws Exception {
            events.add(name);
            throw new Exception("close " + name);
        }
    }

    static Handle acquire(boolean fail) throws Exception {
        if (fail) throw new Exception("acquire");
        return new Handle("b");
    }

    static void check(boolean partial, boolean body, String primary, String... suppressed) {
        events.clear();
        try (var a = new Handle("a"); var b = acquire(partial)) {
            if (body) throw new Exception("body");
        } catch (Exception e) {
            var secondary = Arrays.stream(e.getSuppressed()).map(Throwable::getMessage).toList();
            var order = partial ? List.of("a") : List.of("b", "a");
            if (!e.getMessage().equals(primary) || !secondary.equals(List.of(suppressed))
                    || !events.equals(order)) throw new AssertionError(e);
            System.out.println(primary + " / " + secondary + " / " + events);
            return;
        }
        throw new AssertionError("expected failure");
    }

    public static void main(String[] args) {
        check(false, false, "close b", "close a");
        check(false, true, "body", "close b", "close a");
        check(true, false, "acquire", "close a");
    }
}
