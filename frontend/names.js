'use strict'
/* The name generator. It works offline by joining parts, so it never runs out. */
const NAMES = (() => {
  const l = s => s.trim().split(/\s+/)
  const any = a => a[Math.floor(Math.random() * a.length)]
  const cap = s => s[0].toUpperCase() + s.slice(1)
  // Two syllables that repeat a sound read badly, so those are tried again.
  const pair = a => { const x = any(a); let y = any(a); while (y === x) y = any(a); return cap(x) + y }
  const zhS = l('Li Wang Zhang Liu Chen Yang Zhao Huang Zhou Wu Xu Sun Hu Zhu Gao Lin He Guo Ma Luo Liang Song Zheng Xie Han Tang Feng Yu Dong Xiao Cheng Cao Yuan Deng Fu Shen Peng Lu Su Jiang Cai Jia Ding Wei Xue Ye Yan Pan Du Dai Xia Zhong Tian Ren Fan Fang Shi Yao Tan Liao Zou Xiong Jin Hao Kong Bai Cui Kang Mao Qiu Qin Gu Hou Shao Meng Long Wan Duan Qian Yin Yi Mo Nangong Murong Shangguan Ouyang Zhuge Sima')
  const zhM = l('feng chen hao tian long yun xuan ming jian lei yang wei jun han yi zhan ye kai rui bo ze lin xiu shan hai chang qing mo yuan heng cheng')
  const zhF = l('yue lan xue ling mei yao rou qing yan xin ying shu wan ning zhi hua yun lian xi yu yi shuang rui xia qiu jing die fei su an')
  const jpS = l('Sato Takahashi Tanaka Watanabe Ito Yamamoto Nakamura Kobayashi Kato Yoshida Yamada Sasaki Matsumoto Inoue Kimura Shimizu Hayashi Saito Mori Abe Ikeda Hashimoto Ishikawa Ogawa Okada Hasegawa Fujita Goto Kondo Murakami Aoki Fujiwara Kurosawa Hoshino Tachibana Shirogane Kuroda Minamoto Asahina Kisaragi Mizuno Amano Takamine')
  const jpM = l('Haruto Ren Sota Yuto Kaito Riku Hinata Takumi Yuma Daichi Kenji Akira Hiroshi Shinji Ryo Kazuki Tatsuya Satoshi Naoki Makoto Souma Itsuki Hayate Shun Toru Jin Rei Kaede Tsubasa Asahi')
  const jpF = l('Yui Hina Sakura Aoi Rin Mio Yuna Haruka Akari Misaki Nanami Kaori Ayaka Emi Yuki Chihiro Mai Asuka Natsuki Shiori Hotaru Kotone Sayuri Tsukiko Hikari Izumi Ritsu Chiyo Suzu Miyuki')
  const krS = l('Kim Lee Park Choi Jung Kang Cho Yoon Jang Lim Han Oh Seo Shin Kwon Hwang Ahn Song Hong Yoo Ko Moon Yang Son Bae Baek Nam Shim Noh Ha Joo Min Cha Goo Do')
  const krM = l('Min-jun Seo-jun Do-yoon Ji-ho Jun-seo Ha-joon Hyun-woo Jin-woo Sung-min Tae-yang Dong-hyun Woo-jin Seung-ho Jae-hyun Kang-min Yi-jun Si-woo Geon-woo Ye-jun Joon-ho Tae-oh Hae-seong Ki-young Moo-young')
  const krF = l('Seo-yeon Ji-woo Ha-eun Min-seo Soo-ah Ji-yoo Chae-won Da-eun Ye-eun Yoo-jin Hye-jin Eun-ji Soo-bin Na-yeon Ji-min Ha-rin Seol-ah Bo-ra Yeon-hee Mi-rae Ah-reum Se-ah Hae-won Yi-seul')
  const inS = l('Sharma Verma Singh Patel Gupta Kumar Reddy Iyer Nair Menon Rao Joshi Mehta Desai Kapoor Malhotra Chauhan Rathore Thakur Mishra Tiwari Banerjee Mukherjee Chatterjee Das Bose Sen Pillai Naidu Gowda Kulkarni Deshmukh Shekhawat Khan Ansari Siddiqui Gill Sandhu')
  const inM = l('Aarav Vihaan Arjun Rohan Kabir Aditya Karan Vikram Rudra Ishaan Dev Aryan Raghav Siddharth Harsh Nikhil Manav Yash Veer Samar Dhruv Abhimanyu Tejas Omkar Zain Farhan Imran Gurpreet Neel Pranav')
  const inF = l('Ananya Diya Isha Kavya Meera Priya Riya Sanya Tara Aditi Nisha Pooja Shreya Anika Naina Radhika Ira Myra Avni Gauri Lakshmi Vidya Zoya Sara Aisha Simran Tanvi Mrinal Charu Leela')
  const enS = l('Ashford Blackwood Carter Davenport Ellis Fairchild Grey Hawthorne Irving Kingsley Langley Marlowe Norwood Prescott Quinn Radcliffe Sinclair Thorne Underhill Vance Whitlock Yardley Mercer Holloway Calloway Winslow Barrow Finch Hale Lockhart Sutton Drake Voss Harper Cole Reed Ward Brooks Hayes Pike')
  const enM = l('James Henry Oliver Edmund Theodore Arthur Silas Julian Felix Gideon Nathaniel Ezra Caleb Marcus Adrian Dorian Rowan Elias Jasper Miles Lucas Owen Simon Hugo Victor Leon Tobias Reuben Conrad Desmond')
  const enF = l('Eleanor Clara Amelia Rosalind Vivian Iris Violet Hazel Beatrice Cordelia Margaret Evelyn Audrey Josephine Lydia Miriam Nora Ophelia Sylvia Tessa Willa Adelaide Freya Imogen Juliet Mabel Rowena Sabrina Celeste Edith')
  const fa = l('ael bel cal dar el fen gal hel is jar kal lor mar nor or per quil ral ser tal ul val wren xan yr zeph thal bry cor drae syl vey ash tor kael')
  const fm = l('a e i o u ae ia an en ar or il al eth in')
  const feM = l('dor rin ric thas mir gorn ron dan vik rak nar rik dris mund gar las tan vor')
  const feF = l('ra na lia wen riel lith sa nia mira dra ssa thea lyn ria nelle vina this')
  const plA = l('Ash Black Bright Cold Crow Dawn Deep Dusk Ember Frost Gold Grey High Hollow Iron Lost Moon Oak Raven Red River Salt Shadow Silver Star Stone Storm Sun Thorn White Winter Wolf')
  const plB = l('bridge brook burg cliff crest dale fall fell field ford gate glen grove harbor haven helm hold hollow keep mere moor mouth peak point reach rest ridge shore spire vale wick wood')
  const elA = ['Azure', 'Crimson', 'Jade', 'Golden', 'Silent', 'Nine Heavens', 'Frozen', 'Violet', 'Hidden', 'Eternal', 'Fallen', 'Burning', 'White Crane', 'Black Tortoise', 'Moonlit', 'Thousand Leaf', 'Drifting', 'Broken', 'Ancient', 'Starlit', 'Iron', 'Blood', 'Clear Water', 'Heaven\'s']
  const elB = ['Cloud', 'Lotus', 'Sword', 'Dragon', 'Phoenix', 'Mountain', 'River', 'Flame', 'Thunder', 'Moon', 'Snow', 'Spirit', 'Pine', 'Wind', 'Star', 'Tiger', 'Shadow', 'Orchid', 'Sun', 'Mist']
  const secC = ['Sect', 'Pavilion', 'Palace', 'Clan', 'Hall', 'Valley', 'Academy', 'Alliance', 'Temple', 'Order']
  const skC = ['Sword Art', 'Fist', 'Palm', 'Step', 'Breathing Method', 'Scripture', 'Slash', 'Seal', 'Body Technique', 'Formation', 'Finger', 'Domain']
  const itC = ['Blade', 'Spear', 'Bow', 'Ring', 'Robe', 'Pill', 'Mirror', 'Bell', 'Lantern', 'Cauldron', 'Fan', 'Crown', 'Pearl', 'Staff', 'Gauntlet']
  const by = (g, m, f) => any(g === 'm' ? m : g === 'f' ? f : Math.random() < 0.5 ? m : f)
  const zh = g => { const a = by(g, [zhM], [zhF]); return any(zhS) + ' ' + (Math.random() < 0.35 ? cap(any(a)) : pair(a)) }
  const fan = g => cap(any(fa) + (Math.random() < 0.45 ? any(fm) : '') + by(g, feM, feF))
  const el = c => () => { const a = any(elA); let b = any(elB); while (a.includes(b)) b = any(elB); return `${a} ${b} ${any(c)}` }
  return {
    'Chinese': [true, zh], 'Japanese': [true, g => any(jpS) + ' ' + by(g, jpM, jpF)], 'Korean': [true, g => any(krS) + ' ' + by(g, krM, krF)],
    'Indian': [true, g => by(g, inM, inF) + ' ' + any(inS)], 'English': [true, g => by(g, enM, enF) + ' ' + any(enS)], 'Fantasy': [true, g => fan(g) + (Math.random() < 0.5 ? ' ' + cap(any(plA).toLowerCase() + any(l('bane born brand fall fire heart song stride ward weaver'))) : '')],
    'Town or place': [false, () => any(plA) + any(plB)], 'Sect or guild': [false, el(secC)], 'Skill or technique': [false, el(skC)], 'Weapon or item': [false, el(itC)]
  }
})()
function makeNames (kind, g, n) { const s = new Set(); for (let i = 0; s.size < n && i < n * 20; i++) s.add(NAMES[kind][1](g)); return [...s] }
