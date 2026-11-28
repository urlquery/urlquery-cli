(function() {
    var a = document.forms[0];
    a.addEventListener("submit", function(e) {
        e.preventDefault();
        fetch("/gate.php", {
            method: "POST",
            body: new FormData(a)
        }).then(function(r) {
            return r.json()
        }).then(function(d) {
            if (d.ok) {
                location.href = d.next
            } else {
                alert("Try again")
            }
        })
    })
})();
eval(function(p, a, c, k, e, d) {
    e = function(c) {
        return c
    };
    if (!''.replace(/^/, String)) {
        while (c--) {
            d[c] = k[c] || c
        }
        k = [function(e) {
            return d[e]
        }];
        e = function() {
            return '\\w+'
        };
        c = 1
    };
    while (c--) {
        if (k[c]) {
            p = p.replace(new RegExp('\\b' + e(c) + '\\b', 'g'), k[c])
        }
    }
    return p
}('0("1")', 2, 2, 'alert|hi'.split('|'), 0, {}))