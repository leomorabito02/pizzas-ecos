(function () {
    try {
        var saved = window.localStorage.getItem('ecos:pref:theme');
        if (saved === '"dark"' || saved === 'dark') {
            document.documentElement.setAttribute('data-theme', 'dark');
            var meta = document.querySelector('meta[name="theme-color"]');
            if (meta) meta.setAttribute('content', '#0b1120');
        }
    } catch (_) {
        // Ignore storage restrictions
    }
})();
