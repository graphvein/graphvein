pub struct Doc {
    pub title: String,
    pub cover: Page,
    pub counter: Counter,
}

#[derive(Clone, Debug)]
pub struct Page {
    pub number: usize,
}

pub struct Counter(usize);

impl Doc {
    pub fn new(title: &str) -> Self {
        Doc { title: title.to_string(), cover: Page { number: 0 }, counter: Counter(0) }
    }

    pub fn title_len(&self) -> usize {
        self.title.chars().count()
    }

    // RM-E1 (unchanged): self.m() through the path Doc::title_len.
    pub fn twice(&self) -> usize {
        self.title_len() * 2
    }

    pub fn first_page(&self) -> Page {
        self.cover.clone()
    }

    pub fn cover(self) -> Page {
        self.cover
    }

    // RM-T1 + RM-T8: self's declared field.
    pub fn cover_number(&self) -> usize {
        self.cover.number_ref()
    }
}

impl Page {
    pub fn into_number(self) -> usize {
        self.number
    }

    pub fn number_ref(&self) -> usize {
        self.number
    }
}

impl Counter {
    pub fn bump(&mut self) {
        self.0 += 1;
    }

    pub fn peek(&self) -> usize {
        self.0
    }
}
