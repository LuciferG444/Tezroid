# The little novels that stand in the pictures of Help.
import zipfile,random,os
os.makedirs('/tmp/hp/Download',exist_ok=True); os.makedirs('/tmp/hp/Books',exist_ok=True)
S=['Mira walked along the old harbour wall and counted the lamps.','Someone had lit them early, long before the evening came.','The water was still, and her boat lay where she had left it.','Tomas called from the far end of the pier, but the wind took his words.','She held the letter against her coat and did not open it.','A bell rang twice in the fog, and then it was quiet again.','“You should not be here so late,” said the keeper.','“Neither should you,” she answered, and he laughed.','The steps were wet, and the rail was cold under her hand.','Far out, a light moved slowly from left to right.','Nobody in the town spoke about the ship any more.','He gave her the key without a word and went back inside.','Rain began to fall on the roofs behind them.','In the morning the lamps were dark, and the wall was empty.','She wrote the number down, crossed it out, and wrote it again.','The gulls came first, and the boats came after them.']
N=['Salt','A Letter','Fog','Under the Bridge','The Keeper','Low Tide','Glass','The Lamp','Two Bells','North Wind','A Borrowed Key','Home']
def ps(i):
    r=random.Random(i); o=[]
    for k in range(9):
        o.append(' '.join(r.sample(S,r.randint(2,4))))
    return o
def book(p,title,by,files,toc=True,ad=''):
    z=zipfile.ZipFile(p,'w'); z.writestr('META-INF/container.xml','<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>'); man=sp=nav=''
    for n,chs in enumerate(files):
        man+=f'<item id="c{n}" href="c{n}.xhtml" media-type="application/xhtml+xml"/>'; sp+=f'<itemref idref="c{n}"/>'; b=''
        for i in chs:
            t=f'Chapter {i}: {N[(i-1)%12]}'; nav+=f'<navPoint><navLabel><text>{t}</text></navLabel><content src="c{n}.xhtml"/></navPoint>' if toc else ''
            b+=(f'<h1>{t}</h1>' if toc else f'<p>{t}</p>')+''.join(f'<p>{x}</p>' for x in ps(i))+(f'<p>{ad}</p>' if ad else '')
        z.writestr(f'c{n}.xhtml',f'<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body>{b}</body></html>')
    z.writestr('c.opf',f'<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>{title}</dc:title><dc:creator>{by}</dc:creator><dc:language>en</dc:language></metadata><manifest><item id="n" href="t.ncx" media-type="application/x-dtbncx+xml"/>{man}</manifest><spine toc="n">{sp}</spine></package>')
    z.writestr('t.ncx',f'<ncx><navMap>{nav}</navMap></ncx>'); z.close()
one=lambda a,b:[[i] for i in range(a,b+1)]
book('/tmp/hp/Download/The Last Lamp.epub','The Last Lamp','Ana Reyes',one(11,24)); book('/tmp/hp/newer.epub','The Last Lamp','Ana Reyes',one(1,24))
book('/tmp/hp/Download/Harbour Lights.epub','Harbour Lights','Ana Reyes',[list(range(1,13))],False)
book('/tmp/hp/Books/North of Winter.epub','North of Winter','J. Marsh',one(1,18),ad='Read this novel for free on lampnovels.example'); book('/tmp/hp/Books/The Glass Orchard.epub','The Glass Orchard','Lena Vogt',one(1,9))
