static:
	mkdir $@

static/pico.min.css:
	mkdir $(@D)\
	&& curl -L $@ https://github.com/picocss/pico/archive/refs/tags/v2.1.1.tar.gz\
	| tar -xzf - -C $(@D) --strip-components=2 pico-2.1.1/css/pico.min.css

static/htmx.min.js:
	mkdir $(@D)\
	&& curl -LO https://cdn.jsdelivr.net/npm/htmx.org@2.0.6/dist/htmx.min.js

static/pure-min.css: static
	curl -Lo $@ https://cdn.jsdelivr.net/npm/purecss@3.0.0/build/pure-min.css
