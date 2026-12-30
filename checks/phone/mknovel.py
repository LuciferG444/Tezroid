import zipfile,sys
def tale(p,title,nums,words=60):
    z=zipfile.ZipFile(p,'w'); z.writestr('META-INF/container.xml','<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>'); man=sp=nav=''
    for i in nums:
        man+=f'<item id="c{i}" href="c{i}.xhtml" media-type="application/xhtml+xml"/>'; sp+=f'<itemref idref="c{i}"/>'; nav+=f'<navPoint><navLabel><text>Chapter {i}: Road {i*7}</text></navLabel><content src="c{i}.xhtml"/></navPoint>'
        ps=''.join(f'<p>Paragraph {k} of part {i}. Arlen walked past gate {i*31+k*7} and counted {i*k+3} lamps before tower {i*13+k} came into view near the river, where boat {i*5+k*3} waited for him.</p>' for k in range(1,16))
        z.writestr(f'c{i}.xhtml',f'<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body><h1>Chapter {i}: Road {i*7}</h1>{ps}</body></html>')
    z.writestr('c.opf',f'<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>{title}</dc:title></metadata><manifest><item id="n" href="t.ncx" media-type="application/x-dtbncx+xml"/>{man}</manifest><spine toc="n">{sp}</spine></package>')
    z.writestr('t.ncx',f'<ncx><navMap>{nav}</navMap></ncx>'); z.close()
r=lambda a,b:list(range(a,b+1))
tale('/tmp/u/old.epub','The Long Road',r(1,4)+r(7,10)); tale('/tmp/u/new.epub','The Long Road',r(1,20)); tale('/tmp/u/other.epub','Quite Another Tale',[901,902,903])
z=zipfile.ZipFile('/tmp/u/two.zip','w'); z.write('/tmp/u/new.epub','new.epub'); z.write('/tmp/u/other.epub','other.epub'); z.close()

tale('/tmp/u/harbour.epub','Harbour Lights',r(1,8))
def lump(p,title,n):
    z=zipfile.ZipFile(p,'w'); z.writestr('META-INF/container.xml','<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>')
    names=['The Lamp','Salt','A Letter','Fog','Under the Bridge','The Keeper','Low Tide','Glass']
    b=''.join(f'<p>Chapter {i}: {names[i%8]}</p>'+''.join(f'<p>Line {k} of part {i}. Mira walked along the old harbour wall, counting {i*k+3} lamps, and wondered who had lit them so early in the evening. The water was still, and boat {i*5+k*3} lay where she had left it.</p>' for k in range(1,13)) for i in range(1,n+1))
    z.writestr('all.xhtml',f'<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body>{b}</body></html>')
    z.writestr('c.opf',f'<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>{title}</dc:title><dc:creator>Ana Reyes</dc:creator></metadata><manifest><item id="a" href="all.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>'); z.close()
lump('/tmp/u/lump.epub','Harbour Lights',12)
tale('/tmp/u/late.epub','The Long Road',r(11,20))
tale('/tmp/u/some.epub','The Long Road',[1,2,3,8,10])
def boldbook(p):
    z=zipfile.ZipFile(p,'w'); z.writestr('META-INF/container.xml','<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>')
    for i in (1,2): z.writestr(f'c{i}.xhtml',f'<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body><h1>Chapter {i}: Loud</h1>'+''.join(f'<p><b>Line {k} of a page that a website made bold by mistake, all of it.</b></p>' if i==1 else f'<p>Line {k} has only <b>one word</b> in bold.</p>' for k in range(12))+'</body></html>')
    z.writestr('c.opf','<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Loud Pages</dc:title></metadata><manifest><item id="a" href="c1.xhtml" media-type="application/xhtml+xml"/><item id="b" href="c2.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>'); z.close()
boldbook('/tmp/u/loud.epub')
